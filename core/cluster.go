package core

import (
	"container/heap"
)

type clusterItem struct {
	avg    float64
	a, b   int
	sa, sb int
}

type clusterHeap []clusterItem

func (h clusterHeap) Len() int { return len(h) }
func (h clusterHeap) Less(i, j int) bool {
	if h[i].avg != h[j].avg {
		return h[i].avg < h[j].avg
	}
	if h[i].a != h[j].a {
		return h[i].a < h[j].a
	}
	return h[i].b < h[j].b
}
func (h clusterHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *clusterHeap) Push(x any)   { *h = append(*h, x.(clusterItem)) }
func (h *clusterHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}

// aggCluster performs adjacency-constrained average-linkage clustering over
// the contact graph. Starting from single communities, it repeatedly merges
// the adjacent pair of clusters whose mean boundary distance is smallest,
// until that minimum reaches threshold. Distances are averaged over contact
// edges that actually exist, so two clusters joined by a single distant
// contact are not pulled together by all the pairs that never touch. Every
// cluster is a contiguous language area. It returns the cluster ID for every
// community, numbered in order of first appearance.
func aggCluster(C int, edges []AdjEdge, threshold float64) []int {
	h := &clusterHeap{}
	size := make([]int, C, 2*C)
	alive := make([]bool, C, 2*C)
	owner := make([]int, C, 2*C)
	sum := make([]map[int]float64, C, 2*C) // sum of edge distances
	cnt := make([]map[int]int, C, 2*C)     // number of boundary edges
	for i := 0; i < C; i++ {
		size[i] = 1
		alive[i] = true
		owner[i] = i
		sum[i] = map[int]float64{}
		cnt[i] = map[int]int{}
	}
	push := func(a, b int, s float64, n int) {
		sa, sb := size[a], size[b]
		heap.Push(h, clusterItem{avg: s / float64(n), a: a, b: b, sa: sa, sb: sb})
	}
	// Initial sums between adjacent communities. Duplicate edges keep the
	// smallest distance, matching a single contact route.
	for _, e := range edges {
		a, b := e.A, e.B
		if a == b || a < 0 || b < 0 || a >= C || b >= C {
			continue
		}
		if old, ok := sum[a][b]; ok {
			if e.Dist < old {
				sum[a][b], sum[b][a] = e.Dist, e.Dist
			}
			continue
		}
		sum[a][b] = e.Dist
		sum[b][a] = e.Dist
		cnt[a][b] = 1
		cnt[b][a] = 1
		push(a, b, e.Dist, 1)
	}
	next := C
	for h.Len() > 0 {
		it := heap.Pop(h).(clusterItem)
		if !alive[it.a] || !alive[it.b] || size[it.a] != it.sa || size[it.b] != it.sb {
			continue
		}
		if it.avg >= threshold {
			break
		}
		a, b := it.a, it.b
		c := next
		next++
		size = append(size, size[a]+size[b])
		alive = append(alive, true)
		sum = append(sum, map[int]float64{})
		cnt = append(cnt, map[int]int{})
		owner = append(owner, c)
		owner[a], owner[b] = c, c
		alive[a], alive[b] = false, false
		keys := map[int]struct{}{}
		for x := range sum[a] {
			keys[x] = struct{}{}
		}
		for x := range sum[b] {
			keys[x] = struct{}{}
		}
		for x := range keys {
			if x == a || x == b || !alive[x] {
				continue
			}
			s := sum[a][x] + sum[b][x]
			n := cnt[a][x] + cnt[b][x]
			delete(sum[x], a)
			delete(sum[x], b)
			delete(cnt[x], a)
			delete(cnt[x], b)
			if n > 0 {
				sum[x][c] = s
				sum[c][x] = s
				cnt[x][c] = n
				cnt[c][x] = n
				push(c, x, s, n)
			}
		}
		sum[a] = map[int]float64{}
		sum[b] = map[int]float64{}
		cnt[a] = map[int]int{}
		cnt[b] = map[int]int{}
	}
	// Number final clusters by order of first appearance.
	out := make([]int, C)
	ids := map[int]int{}
	for i := 0; i < C; i++ {
		root := i
		for owner[root] != root {
			root = owner[root]
		}
		id, ok := ids[root]
		if !ok {
			id = len(ids)
			ids[root] = id
		}
		out[i] = id
	}
	return out
}
