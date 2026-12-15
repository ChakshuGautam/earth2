package core

import "testing"

func TestBuildRoads(t *testing.T) {
	p, err := GeneratePlanet(LabSettings("roads-test"))
	if err != nil {
		t.Fatal(err)
	}
	roads := BuildRoads(p)
	if len(roads) < len(p.Settlements)/2 {
		t.Fatalf("only %d roads for %d settlements", len(roads), len(p.Settlements))
	}
	for _, r := range roads {
		if r.Cells[0] != p.Settlements[r.From].Cell || r.Cells[len(r.Cells)-1] != p.Settlements[r.To].Cell {
			t.Fatalf("road %d-%d does not join its settlements", r.From, r.To)
		}
		for i, c := range r.Cells {
			if !p.Land[c] {
				t.Fatalf("road %d-%d crosses sea at cell %d", r.From, r.To, c)
			}
			if i > 0 {
				adj := false
				for _, nb := range p.Grid.Cells[r.Cells[i-1]].Neigh {
					adj = adj || nb == c
				}
				if !adj {
					t.Fatalf("road %d-%d jumps between non-adjacent cells", r.From, r.To)
				}
			}
		}
	}
	// deterministic
	again := BuildRoads(p)
	if len(again) != len(roads) {
		t.Fatalf("non-deterministic: %d vs %d roads", len(again), len(roads))
	}
	for i := range roads {
		if roads[i].From != again[i].From || roads[i].To != again[i].To || len(roads[i].Cells) != len(again[i].Cells) {
			t.Fatalf("non-deterministic road %d", i)
		}
	}
	hw := 0
	for _, r := range roads {
		if r.Class == "highway" {
			hw++
		}
	}
	t.Logf("%d settlements, %d roads (%d highways)", len(p.Settlements), len(roads), hw)
}
