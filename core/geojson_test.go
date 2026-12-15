package core

import (
	"encoding/json"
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
			}
		})
	}
}
