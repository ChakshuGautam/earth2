package core

import (
	"math"
	"testing"
)

func TestGridTopology(t *testing.T) {
	for _, n := range []int{1, 2, 8, 32} {
		g, err := BuildGrid(n)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := len(g.Cells), 10*n*n+2; got != want {
			t.Fatalf("n=%d: cells=%d want %d", n, got, want)
		}
		if got, want := len(g.Triangles), 20*n*n; got != want {
			t.Fatalf("n=%d: triangles=%d want %d", n, got, want)
		}
		minArea, maxArea := math.Inf(1), 0.0
		sumArea := 0.0
		pentagons, hexagons := 0, 0
		for _, c := range g.Cells {
			if len(c.Neigh) == 5 {
				pentagons++
			} else if len(c.Neigh) == 6 {
				hexagons++
			} else {
				t.Fatalf("n=%d cell %d has %d neighbours", n, c.ID, len(c.Neigh))
			}
			if len(c.Corners) != len(c.Neigh) {
				t.Fatalf("n=%d cell %d corners=%d neighbours=%d", n, c.ID, len(c.Corners), len(c.Neigh))
			}
			if c.AreaKm2 < minArea {
				minArea = c.AreaKm2
			}
			if c.AreaKm2 > maxArea {
				maxArea = c.AreaKm2
			}
			sumArea += c.AreaKm2
			// Symmetric adjacency.
			for _, nb := range c.Neigh {
				found := false
				for _, back := range g.Cells[nb].Neigh {
					if back == c.ID {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("n=%d adjacency not symmetric %d -> %d", n, c.ID, nb)
				}
			}
		}
		if pentagons != 12 {
			t.Fatalf("n=%d: pentagons=%d want 12", n, pentagons)
		}
		if ratio := maxArea / minArea; ratio >= 3.0 {
			t.Fatalf("n=%d: area ratio %.3f >= 3", n, ratio)
		}
		earth := 4 * math.Pi * EarthRadiusKm * EarthRadiusKm
		if math.Abs(sumArea-earth)/earth > 0.002 {
			t.Fatalf("n=%d: total area %.0f vs sphere %.0f", n, sumArea, earth)
		}
		_ = hexagons
	}
}

func TestVecRoundTrip(t *testing.T) {
	for _, p := range [][2]float64{{0, 0}, {45, 90}, {-33.3, -71.2}, {89, 179}, {-80, -10}} {
		lat, lon := VecToLatLon(LatLonToVec(p[0], p[1]))
		if math.Abs(lat-p[0]) > 1e-9 || math.Abs(lon-p[1]) > 1e-9 {
			t.Fatalf("round trip %v -> (%f,%f)", p, lat, lon)
		}
	}
}
