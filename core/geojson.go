package core

import (
	"math"
	"sort"
)

// sortedKeys returns m's keys in ascending order so output is deterministic.
func sortedKeys[V any](m map[int]V) []int {
	ks := make([]int, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Ints(ks)
	return ks
}

type Feature struct {
	Type       string         `json:"type"`
	Properties map[string]any `json:"properties"`
	Geometry   map[string]any `json:"geometry"`
}

type FeatureCollection struct {
	Type     string    `json:"type"`
	Features []Feature `json:"features"`
}

func q(v float64) int64 { return int64(math.Round(v * 1e6)) }

type qpt struct{ x, y int64 }

func qkey(lon, lat float64) qpt { return qpt{q(lon), q(lat)} }

// RegionsFromLabels builds a FeatureCollection where each contiguous region of
// cells sharing the same label becomes one polygon (or multipolygon). Cells
// with label < 0 are skipped. prop maps a label to feature properties.
func RegionsFromLabels(g *Grid, labels []int, prop func(label int) map[string]any) *FeatureCollection {
	fc := &FeatureCollection{Type: "FeatureCollection"}

	// edge key -> cells sharing it
	type edgeKey struct{ a, b qpt }
	canonical := func(a, b qpt) edgeKey {
		if a.x > b.x || (a.x == b.x && a.y > b.y) {
			a, b = b, a
		}
		return edgeKey{a, b}
	}
	edgeCells := map[edgeKey][]int{}
	for c := range g.Cells {
		corners := g.Cells[c].Corners
		n := len(corners)
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			a := qkey(corners[i][0], corners[i][1])
			b := qkey(corners[j][0], corners[j][1])
			ek := canonical(a, b)
			edgeCells[ek] = append(edgeCells[ek], c)
		}
	}

	type dEdge struct {
		s, e   [2]float64
		sk, ek qpt
	}
	byLabel := map[int][]dEdge{}
	for c := range g.Cells {
		lab := labels[c]
		if lab < 0 {
			continue
		}
		corners := g.Cells[c].Corners
		n := len(corners)
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			a := qkey(corners[i][0], corners[i][1])
			b := qkey(corners[j][0], corners[j][1])
			ek := canonical(a, b)
			others := edgeCells[ek]
			otherLab := -2
			for _, oc := range others {
				if oc == c {
					continue
				}
				otherLab = labels[oc]
				break
			}
			if otherLab == lab {
				continue
			}
			byLabel[lab] = append(byLabel[lab], dEdge{
				s:  [2]float64{corners[i][0], corners[i][1]},
				e:  [2]float64{corners[j][0], corners[j][1]},
				sk: a, ek: b,
			})
		}
	}

	// Labels that cover the entire grid (a single region) have no boundary
	// edges and would otherwise vanish. Emit a world-covering rectangle for
	// each such label.
	present := map[int]bool{}
	for _, lab := range labels {
		if lab >= 0 {
			present[lab] = true
		}
	}
	for _, lab := range sortedKeys(present) {
		if _, ok := byLabel[lab]; ok {
			continue
		}
		// world-covering polygon
		ring := [][]float64{{-180, -90}, {180, -90}, {180, 90}, {-180, 90}, {-180, -90}}
		props := map[string]any{}
		if prop != nil {
			for k, v := range prop(lab) {
				props[k] = v
			}
		}
		fc.Features = append(fc.Features, Feature{
			Type:       "Feature",
			Properties: props,
			Geometry:   map[string]any{"type": "Polygon", "coordinates": []interface{}{ring}},
		})
	}

	for _, lab := range sortedKeys(byLabel) {
		edges := byLabel[lab]
		startMap := map[qpt][]int{}
		for idx, ed := range edges {
			startMap[ed.sk] = append(startMap[ed.sk], idx)
		}
		used := make([]bool, len(edges))
		var rings [][][]float64
		for startIdx := 0; startIdx < len(edges); startIdx++ {
			if used[startIdx] {
				continue
			}
			var ring [][2]float64
			cur := startIdx
			for !used[cur] {
				used[cur] = true
				ring = append(ring, edges[cur].s)
				nextPt := edges[cur].ek
				nxt := -1
				for _, cand := range startMap[nextPt] {
					if !used[cand] {
						nxt = cand
						break
					}
				}
				if nxt == -1 {
					break
				}
				cur = nxt
				if cur == startIdx {
					break
				}
			}
			if len(ring) >= 3 {
				rings = append(rings, unwrapRing(ring))
			}
		}
		if len(rings) == 0 {
			continue
		}
		polys := assemblePolygons(rings)
		var geom map[string]any
		if len(polys) == 1 {
			geom = map[string]any{"type": "Polygon", "coordinates": polys[0]}
		} else {
			geom = map[string]any{"type": "MultiPolygon", "coordinates": polys}
		}
		props := map[string]any{}
		if prop != nil {
			for k, v := range prop(lab) {
				props[k] = v
			}
		}
		fc.Features = append(fc.Features, Feature{
			Type:       "Feature",
			Properties: props,
			Geometry:   geom,
		})
	}
	return fc
}

// unwrapRing turns a traced ring into a closed GeoJSON ring that renders
// correctly across the antimeridian. Longitudes are made continuous (each step
// under 180 degrees), so a ring crossing +-180 runs past it instead of jumping
// back across the whole map; MapLibre draws longitudes beyond +-180 on the
// adjacent world copy. A ring that encircles a pole ends 360 degrees from where
// it started; it is closed along that pole's edge.
func unwrapRing(ring [][2]float64) [][]float64 {
	out := make([][]float64, 0, len(ring)+3)
	prev := ring[0][0]
	for _, p := range ring {
		lon := p[0]
		for lon-prev > 180 {
			lon -= 360
		}
		for lon-prev < -180 {
			lon += 360
		}
		out = append(out, []float64{lon, p[1]})
		prev = lon
	}
	first, last := out[0], out[len(out)-1]
	// closing step back to the start, unwrapped the same way
	end := first[0]
	for end-last[0] > 180 {
		end -= 360
	}
	for end-last[0] < -180 {
		end += 360
	}
	if math.Abs(end-first[0]) > 1e-9 {
		// Tracing keeps the region on the right of the ring: a westward lap
		// encloses the north pole, an eastward lap the south pole.
		pole := 90.0
		if end > first[0] {
			pole = -90
		}
		// finish the lap (to the start shifted by 360), then run along the
		// pole edge back to the start's longitude
		out = append(out, []float64{end, first[1]}, []float64{end, pole}, []float64{first[0], pole})
	}
	out = append(out, []float64{first[0], first[1]})
	return out
}

// ringArea is the planar signed area of a closed ring in lon/lat space
// (positive = counter-clockwise).
func ringArea(r [][]float64) float64 {
	a := 0.0
	for i := 0; i+1 < len(r); i++ {
		a += r[i][0]*r[i+1][1] - r[i+1][0]*r[i][1]
	}
	return a / 2
}

// pointInRing is an even-odd test of (x, y) against a closed ring.
func pointInRing(x, y float64, r [][]float64) bool {
	in := false
	for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
		xi, yi, xj, yj := r[i][0], r[i][1], r[j][0], r[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}

// assemblePolygons groups traced rings into polygons. Tracing keeps the region
// on the right, so outer boundaries run clockwise and holes (lakes, enclaves)
// counter-clockwise. Each hole joins the outer ring that contains it; the
// winding is then flipped to RFC 7946 order (outer CCW, holes CW).
func assemblePolygons(rings [][][]float64) [][][][]float64 {
	var outers, holes [][][]float64
	for _, r := range rings {
		if ringArea(r) <= 0 {
			outers = append(outers, r)
		} else {
			holes = append(holes, r)
		}
	}
	if len(outers) == 0 { // degenerate: treat everything as outer
		outers, holes = rings, nil
	}
	polys := make([][][][]float64, len(outers))
	for i, o := range outers {
		polys[i] = [][][]float64{reverseRing(o)}
	}
	for _, h := range holes {
		best := -1
		bestArea := math.Inf(1)
		for i, o := range outers {
			a := -ringArea(o)
			if a >= bestArea {
				continue
			}
			// longitudes may be unwrapped past +-180 on either ring
			for _, shift := range []float64{0, 360, -360} {
				if pointInRing(h[0][0]+shift, h[0][1], o) {
					best, bestArea = i, a
					break
				}
			}
		}
		if best < 0 {
			continue // no container found; drop rather than paint the hole
		}
		polys[best] = append(polys[best], reverseRing(h))
	}
	return polys
}

func reverseRing(r [][]float64) [][]float64 {
	out := make([][]float64, len(r))
	for i := range r {
		out[i] = r[len(r)-1-i]
	}
	return out
}
