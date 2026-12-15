package core

import (
	"math"
	"testing"
)

func TestLabPlanetStages(t *testing.T) {
	s := LabSettings("earth2-test")
	p, err := GeneratePlanet(s)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("cells=%d land=%s mountains=%d collisions=%d settlements=%d",
		len(p.Grid.Cells), fmtPct(p.LandShareActual()), countMountains(p), p.CollisionEdges, len(p.Settlements))

	// Sea level: land share within 1 point of target.
	if math.Abs(p.LandShareActual()-s.LandShare) > 0.01 {
		t.Fatalf("land share %.4f not within 1 point of %.4f", p.LandShareActual(), s.LandShare)
	}
	// No land above 80 degrees latitude.
	for c, l := range p.Land {
		if l && math.Abs(p.Grid.Cells[c].Lat) > s.MaxLandLat {
			t.Fatalf("land at latitude %.2f", p.Grid.Cells[c].Lat)
		}
	}
	// Plates connected.
	for pi := range p.Plates {
		if !plateConnected(p, pi) {
			t.Fatalf("plate %d is not connected", pi)
		}
	}
	// Mountains near colliding edges.
	mount, near := 0, 0
	for c := 0; c < len(p.Grid.Cells); c++ {
		if p.Land[c] && p.ElevKm[c] >= s.MountainElevKm {
			mount++
			if p.DistToCollisionKm[c] <= s.UpliftFadeKm {
				near++
			}
		}
	}
	if mount > 0 && float64(near)/float64(mount) < 0.8 {
		t.Fatalf("only %d/%d mountain cells near colliding edges", near, mount)
	}
	// Rivers end in a lake or the sea.
	for c := 0; c < len(p.Grid.Cells); c++ {
		if !p.River[c] {
			continue
		}
		cur := c
		steps := 0
		ok := false
		for steps < len(p.Grid.Cells)+5 {
			if !p.Land[cur] || p.Lake[cur] {
				ok = true
				break
			}
			if p.Down[cur] < 0 {
				break
			}
			cur = p.Down[cur]
			steps++
		}
		if !ok {
			t.Fatalf("river at cell %d does not end in a lake or the sea", c)
		}
	}
	// Climate: sheltered side of ranges is drier than the windward side.
	windRain, leeRain, wn, ln := 0.0, 0.0, 0, 0
	mountCells, windy := 0, 0
	for c := 0; c < len(p.Grid.Cells); c++ {
		if !p.Land[c] || p.ElevKm[c] < s.MountainElevKm {
			continue
		}
		mountCells++
		cl := p.Grid.Cells[c]
		w := windDir(cl.Lat, cl.Lon)
		lee, lc, up := 0.0, 0, 0.0
		un := 0
		for _, nb := range cl.Neigh {
			if !p.Land[nb] {
				continue
			}
			rel := p.Grid.Cells[nb].Pos.Sub(cl.Pos).Dot(w)
			if rel < -0.02 && p.RawHeight[nb] < p.RawHeight[c] {
				lee += p.Rain[nb]
				lc++
			}
			if rel > 0.02 && p.RawHeight[nb] < p.RawHeight[c] {
				up += p.Moisture[nb]
				un++
			}
		}
		if lc == 0 {
			continue
		}
		if up/float64(maxInt(un, 1)) > 0.0 {
			windy++
		}
		windRain += p.Rain[c] / float64(lc) // rain on the windward (lifted) side
		leeRain += lee
		wn++
		ln += lc
	}
	t.Logf("windward mountain rain=%.3f leeward rain=%.3f (n=%d/%d)", windRain/math.Max(1, float64(wn)), leeRain/math.Max(1, float64(ln)), wn, ln)
	if wn == 0 || windRain/float64(wn) <= leeRain/float64(ln)*1.25 {
		t.Fatalf("windward side not clearly wetter than leeward side")
	}
	// Settlements: a few large cities, many small towns.
	if len(p.Settlements) != s.Settlements {
		t.Fatalf("settlements=%d want %d", len(p.Settlements), s.Settlements)
	}
	var total int64
	for i, st := range p.Settlements {
		total += st.Population
		if i > 0 && p.Settlements[i-1].Population < st.Population {
			t.Fatalf("settlements not sorted by population")
		}
	}
	top := int(math.Ceil(float64(len(p.Settlements)) * 0.05))
	var topSum int64
	for i := 0; i < top; i++ {
		topSum += p.Settlements[i].Population
	}
	share := float64(topSum) / float64(total)
	median := p.Settlements[len(p.Settlements)/2].Population
	largest := p.Settlements[0].Population
	t.Logf("settlements pop total=%d top5%%share=%.2f median=%d largest=%d", total, share, median, largest)
	if share < 0.35 || float64(median)/float64(largest) > 0.05 {
		t.Fatalf("settlement size distribution does not look rank-size (share=%.2f median/largest=%.3f)", share, float64(median)/float64(largest))
	}
}

func countMountains(p *Planet) int {
	n := 0
	for c := 0; c < len(p.Grid.Cells); c++ {
		if p.Land[c] && p.ElevKm[c] >= p.Settings.MountainElevKm {
			n++
		}
	}
	return n
}

func plateConnected(p *Planet, plate int) bool {
	g := p.Grid
	start := -1
	total := 0
	for c := 0; c < len(g.Cells); c++ {
		if p.PlateOf[c] == plate {
			total++
			if start < 0 {
				start = c
			}
		}
	}
	if start < 0 {
		return false
	}
	seen := map[int]bool{start: true}
	queue := []int{start}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, nb := range g.Cells[c].Neigh {
			if p.PlateOf[nb] == plate && !seen[nb] {
				seen[nb] = true
				queue = append(queue, nb)
			}
		}
	}
	return len(seen) == total
}
