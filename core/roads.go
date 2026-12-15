package core

import (
	"container/heap"
	"math"
	"sort"
)

// Road is one routed link between two settlements.
type Road struct {
	From, To int         // settlement indices
	Class    string      // "highway" (between major settlements) or "road"
	Cells    []int       // cells along the route
	Coords   [][]float64 // smoothed [lon, lat] polyline, longitudes unwrapped
}

// BuildRoads generates a road network the way people build one: link each
// settlement to its natural neighbours (a relative neighbourhood graph, which
// avoids redundant long links), then route each link along the cheapest path
// over the terrain, using the same travel costs the settlement and language
// models use (slope, biome, rivers). Links are routed shortest first and
// cells that already carry a road are cheaper, so later routes merge into
// shared trunk roads instead of running in parallel. Roads stay on land.
func BuildRoads(p *Planet) []Road {
	S := p.Settlements
	n := len(S)
	if n < 2 {
		return nil
	}
	g := p.Grid
	dist := func(a, b int) float64 { return g.DistKm(S[a].Cell, S[b].Cell) }

	// Candidate links: k nearest neighbours, filtered to the RNG.
	const k = 6
	type link struct {
		a, b int
		d    float64
	}
	seen := map[[2]int]bool{}
	var links []link
	for a := 0; a < n; a++ {
		idx := make([]int, 0, n-1)
		for b := 0; b < n; b++ {
			if b != a {
				idx = append(idx, b)
			}
		}
		sort.Slice(idx, func(i, j int) bool {
			di, dj := dist(a, idx[i]), dist(a, idx[j])
			if di != dj {
				return di < dj
			}
			return idx[i] < idx[j]
		})
		for _, b := range idx[:min(k, len(idx))] {
			key := [2]int{min(a, b), max(a, b)}
			if seen[key] {
				continue
			}
			seen[key] = true
			dab := dist(a, b)
			rng := true
			for c := 0; c < n && rng; c++ {
				if c != a && c != b && math.Max(dist(a, c), dist(b, c)) < dab {
					rng = false
				}
			}
			if rng {
				links = append(links, link{key[0], key[1], dab})
			}
		}
	}
	sort.Slice(links, func(i, j int) bool {
		if links[i].d != links[j].d {
			return links[i].d < links[j].d
		}
		if links[i].a != links[j].a {
			return links[i].a < links[j].a
		}
		return links[i].b < links[j].b
	})

	// Major settlements: the largest ~10%, at least 3.
	major := make([]bool, n)
	nMajor := max(3, n/10)
	for i := range S {
		if S[i].Rank < nMajor {
			major[i] = true
		}
	}

	onRoad := make([]bool, len(g.Cells))
	var roads []Road
	for _, l := range links {
		path := p.routeLand(S[l.a].Cell, S[l.b].Cell, onRoad)
		if path == nil {
			continue // different landmasses
		}
		// Skip absurd detours (e.g. around a whole inland sea).
		if routeKm(g, path) > 2.5*l.d+3*math.Sqrt(p.CellAreaMean) {
			continue
		}
		for _, c := range path {
			onRoad[c] = true
		}
		class := "road"
		if major[l.a] && major[l.b] {
			class = "highway"
		}
		roads = append(roads, Road{From: l.a, To: l.b, Class: class, Cells: path, Coords: smoothPath(g, path)})
	}
	return roads
}

func routeKm(g *Grid, path []int) float64 {
	km := 0.0
	for i := 1; i < len(path); i++ {
		km += g.DistKm(path[i-1], path[i])
	}
	return km
}

// routeLand is Dijkstra over land cells from src to dst; existing road cells
// cost less, so routes share corridors. Returns nil if unreachable.
func (p *Planet) routeLand(src, dst int, onRoad []bool) []int {
	n := len(p.Grid.Cells)
	if !p.Land[src] || !p.Land[dst] {
		return nil
	}
	dist := make([]float64, n)
	prev := make([]int, n)
	for i := range dist {
		dist[i] = math.Inf(1)
		prev[i] = -1
	}
	dist[src] = 0
	h := &minHeap{}
	heap.Push(h, pqItem{src, 0})
	for h.Len() > 0 {
		it := heap.Pop(h).(pqItem)
		if it.val > dist[it.cell] {
			continue
		}
		if it.cell == dst {
			break
		}
		for _, nb := range p.Grid.Cells[it.cell].Neigh {
			if !p.Land[nb] {
				continue
			}
			c := p.EdgeCost(it.cell, nb)
			if onRoad[it.cell] && onRoad[nb] {
				c *= 0.45
			}
			if nd := it.val + c; nd < dist[nb]-1e-12 {
				dist[nb] = nd
				prev[nb] = it.cell
				heap.Push(h, pqItem{nb, nd})
			}
		}
	}
	if math.IsInf(dist[dst], 1) {
		return nil
	}
	var path []int
	for c := dst; c >= 0; c = prev[c] {
		path = append(path, c)
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path
}

// smoothPath turns a cell-centre path into a gently curved polyline (two
// rounds of Chaikin corner cutting), unwrapping longitudes across +-180.
func smoothPath(g *Grid, path []int) [][]float64 {
	pts := make([][]float64, len(path))
	prevLon := g.Cells[path[0]].Lon
	for i, c := range path {
		lon := g.Cells[c].Lon
		for lon-prevLon > 180 {
			lon -= 360
		}
		for lon-prevLon < -180 {
			lon += 360
		}
		pts[i] = []float64{lon, g.Cells[c].Lat}
		prevLon = lon
	}
	for round := 0; round < 2 && len(pts) > 2; round++ {
		out := [][]float64{pts[0]}
		for i := 0; i+1 < len(pts); i++ {
			a, b := pts[i], pts[i+1]
			out = append(out,
				[]float64{0.75*a[0] + 0.25*b[0], 0.75*a[1] + 0.25*b[1]},
				[]float64{0.25*a[0] + 0.75*b[0], 0.25*a[1] + 0.75*b[1]})
		}
		pts = append(out, pts[len(pts)-1])
	}
	for _, q := range pts {
		q[0], q[1] = math.Round(q[0]*1e4)/1e4, math.Round(q[1]*1e4)/1e4
	}
	return pts
}

// RoadsGeoJSON renders roads as LineString features.
func RoadsGeoJSON(p *Planet, roads []Road) *FeatureCollection {
	fc := &FeatureCollection{Type: "FeatureCollection"}
	for _, r := range roads {
		props := map[string]any{"class": r.Class, "km": math.Round(routeKm(p.Grid, r.Cells))}
		if id := p.Settlements[r.From].PlaceID; id != "" {
			props["from"] = id
		}
		if id := p.Settlements[r.To].PlaceID; id != "" {
			props["to"] = id
		}
		fc.Features = append(fc.Features, Feature{
			Type:       "Feature",
			Properties: props,
			Geometry:   map[string]any{"type": "LineString", "coordinates": r.Coords},
		})
	}
	return fc
}
