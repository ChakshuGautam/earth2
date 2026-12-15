package core

import (
	"encoding/json"
	"math"
	"testing"
)

// checkPosition reports whether v is a GeoJSON position: [lon, lat].
func checkPosition(v any) bool {
	p, ok := v.([]any)
	if !ok || len(p) < 2 {
		return false
	}
	_, a := p[0].(float64)
	_, b := p[1].(float64)
	return a && b
}

// checkRing reports whether v is a closed linear ring of >= 4 positions.
func checkRing(v any) bool {
	r, ok := v.([]any)
	if !ok || len(r) < 4 {
		return false
	}
	for _, p := range r {
		if !checkPosition(p) {
			return false
		}
	}
	f, l := r[0].([]any), r[len(r)-1].([]any)
	return f[0] == l[0] && f[1] == l[1]
}

func checkPolygon(v any) bool {
	rs, ok := v.([]any)
	if !ok || len(rs) == 0 {
		return false
	}
	for _, r := range rs {
		if !checkRing(r) {
			return false
		}
	}
	return true
}

// validGeometry checks the coordinate nesting the GeoJSON spec (RFC 7946)
// requires; renderers such as MapLibre silently drop features that fail it.
func validGeometry(t *testing.T, geom map[string]any) {
	t.Helper()
	// round-trip through JSON so we inspect exactly what gets written
	b, err := json.Marshal(geom)
	if err != nil {
		t.Fatal(err)
	}
	var g map[string]any
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	switch g["type"] {
	case "Polygon":
		if !checkPolygon(g["coordinates"]) {
			t.Fatalf("invalid Polygon coordinates: %.200s", b)
		}
	case "MultiPolygon":
		ps, ok := g["coordinates"].([]any)
		if !ok || len(ps) == 0 {
			t.Fatalf("invalid MultiPolygon coordinates: %.200s", b)
		}
		for _, p := range ps {
			if !checkPolygon(p) {
				t.Fatalf("invalid MultiPolygon member: %.200s", b)
			}
		}
	default:
		t.Fatalf("unexpected geometry type %v", g["type"])
	}
}

// noAntimeridianJumps fails if a ring steps more than 180 degrees in
// longitude, which renderers draw as a band across the whole map. Steps along
// a pole edge (both ends at +-90) are allowed.
func noAntimeridianJumps(t *testing.T, geom map[string]any) {
	t.Helper()
	var polys [][][][]float64
	switch c := geom["coordinates"].(type) {
	case [][][]float64:
		polys = [][][][]float64{c}
	case [][][][]float64:
		polys = c
	case []interface{}:
		return // world rectangle, no jumps
	default:
		t.Fatalf("unexpected coordinates type %T", c)
	}
	for _, poly := range polys {
		for _, r := range poly {
			for i := 1; i < len(r); i++ {
				a, b := r[i-1], r[i]
				if math.Abs(a[1]) == 90 && math.Abs(b[1]) == 90 {
					continue
				}
				if math.Abs(b[0]-a[0]) > 180 {
					t.Fatalf("ring jumps %v -> %v", a, b)
				}
			}
		}
	}
}

func TestRegionsFromLabelsValidGeoJSON(t *testing.T) {
	g, err := BuildGrid(8)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(i int) int{
		// two contiguous hemispheres: one ring each (single-ring path)
		"hemispheres": func(i int) int {
			if g.Cells[i].Lat > 0 {
				return 0
			}
			return 1
		},
		// a compact patch away from the antimeridian
		"patch": func(i int) int {
			c := g.Cells[i]
			if c.Lat > 10 && c.Lat < 40 && c.Lon > 10 && c.Lon < 60 {
				return 2
			}
			return -1
		},
		// a patch straddling the antimeridian
		"antimeridian": func(i int) int {
			c := g.Cells[i]
			if c.Lat > -20 && c.Lat < 20 && math.Abs(c.Lon) > 160 {
				return 3
			}
			return -1
		},
		// a polar cap: its boundary encircles the pole
		"polarcap": func(i int) int {
			if g.Cells[i].Lat > 60 {
				return 4
			}
			return 5
		},
		// everything except a polar cap: must close via the other pole
		"notnorthcap": func(i int) int {
			if g.Cells[i].Lat > 60 {
				return -1
			}
			return 6
		},
		// one region covering everything (world-rectangle path)
		"single": func(i int) int { return 0 },
		// several regions with real boundaries (ring-tracing path)
		"several": func(i int) int { return i % 7 },
		// one region plus skipped cells
		"partial": func(i int) int {
			if i%3 == 0 {
				return -1
			}
			return 1
		},
	}
	for name, lab := range cases {
		t.Run(name, func(t *testing.T) {
			labels := make([]int, len(g.Cells))
			for i := range labels {
				labels[i] = lab(i)
			}
			fc := RegionsFromLabels(g, labels, nil)
			if len(fc.Features) == 0 {
				t.Fatal("no features")
			}
			for _, f := range fc.Features {
				validGeometry(t, f.Geometry)
				noAntimeridianJumps(t, f.Geometry)
			}
		})
	}
}

// TestPolarRingClosesViaEnclosedPole checks a ring that encircles a pole is
// closed via the pole the region actually contains.
func TestPolarRingClosesViaEnclosedPole(t *testing.T) {
	g, err := BuildGrid(8)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		in   func(lat float64) bool
		pole float64
	}{
		{"northcap", func(l float64) bool { return l > 60 }, 90},
		{"southcap", func(l float64) bool { return l < -60 }, -90},
		{"notnorthcap", func(l float64) bool { return l <= 60 }, -90},
		{"notsouthcap", func(l float64) bool { return l >= -60 }, 90},
	}
	for _, c := range cases {
		labels := make([]int, len(g.Cells))
		for i, cell := range g.Cells {
			labels[i] = -1
			if c.in(cell.Lat) {
				labels[i] = 0
			}
		}
		fc := RegionsFromLabels(g, labels, nil)
		if len(fc.Features) != 1 {
			t.Fatalf("%s: %d features", c.name, len(fc.Features))
		}
		ring := fc.Features[0].Geometry["coordinates"].([][][]float64)[0]
		got := 0.0
		for _, p := range ring {
			if math.Abs(p[1]) == 90 {
				got = p[1]
			}
		}
		if got != c.pole {
			t.Errorf("%s: closed via %v, want %v", c.name, got, c.pole)
		}
	}
}

// TestRegionWithHole checks an enclosed gap becomes a hole of the surrounding
// polygon (not a separately filled polygon) with RFC 7946 winding.
func TestRegionWithHole(t *testing.T) {
	g, err := BuildGrid(16)
	if err != nil {
		t.Fatal(err)
	}
	labels := make([]int, len(g.Cells))
	for i, c := range g.Cells {
		labels[i] = -1
		outer := math.Abs(c.Lat) < 40 && math.Abs(c.Lon) < 60
		inner := math.Abs(c.Lat) < 15 && math.Abs(c.Lon) < 20
		if outer && !inner {
			labels[i] = 0
		}
	}
	fc := RegionsFromLabels(g, labels, nil)
	if len(fc.Features) != 1 {
		t.Fatalf("features=%d", len(fc.Features))
	}
	geom := fc.Features[0].Geometry
	if geom["type"] != "Polygon" {
		t.Fatalf("type=%v, want Polygon with a hole", geom["type"])
	}
	rings := geom["coordinates"].([][][]float64)
	if len(rings) != 2 {
		t.Fatalf("rings=%d, want 2", len(rings))
	}
	if ringArea(rings[0]) <= 0 || ringArea(rings[1]) >= 0 {
		t.Fatalf("winding: outer %.1f hole %.1f", ringArea(rings[0]), ringArea(rings[1]))
	}
}
