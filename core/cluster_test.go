package core

import "testing"

func TestAggClusterSmall(t *testing.T) {
	// Path 0-1-2-3 with distances .1 .5 .1, threshold .35 -> {0,1},{2,3}
	edges := []AdjEdge{{A: 0, B: 1, Dist: 0.1}, {A: 1, B: 2, Dist: 0.5}, {A: 2, B: 3, Dist: 0.1}}
	got := aggCluster(4, edges, 0.35)
	t.Logf("path: %v", got)
	if got[0] != got[1] || got[2] != got[3] || got[1] == got[2] {
		t.Fatalf("unexpected clusters %v", got)
	}
	// Star centre 0 with leaves at .1 -> one cluster at .35
	edges = []AdjEdge{{A: 0, B: 1, Dist: 0.1}, {A: 0, B: 2, Dist: 0.1}, {A: 0, B: 3, Dist: 0.1}}
	got = aggCluster(4, edges, 0.35)
	t.Logf("star: %v", got)
	for i := 1; i < 4; i++ {
		if got[i] != got[0] {
			t.Fatalf("star not merged: %v", got)
		}
	}
	// Square with all edges .2 except one .5 -> UPGMA merges all but?
	edges = []AdjEdge{{A: 0, B: 1, Dist: 0.2}, {A: 1, B: 2, Dist: 0.2}, {A: 2, B: 3, Dist: 0.2}, {A: 3, B: 0, Dist: 0.5}}
	got = aggCluster(4, edges, 0.35)
	t.Logf("square: %v", got)
}
