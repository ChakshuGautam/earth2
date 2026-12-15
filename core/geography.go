package core

import (
	"sort"
)

func rankAverage(x []float64) []float64 {
	n := len(x)
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(i, j int) bool {
		if x[idx[i]] != x[idx[j]] {
			return x[idx[i]] < x[idx[j]]
		}
		return idx[i] < idx[j]
	})
	r := make([]float64, n)
	for i := 0; i < n; {
		j := i + 1
		for j < n && x[idx[j]] == x[idx[i]] {
			j++
		}
		avg := (float64(i+1) + float64(j)) / 2
		for k := i; k < j; k++ {
			r[idx[k]] = avg
		}
		i = j
	}
	return r
}

// Spearman returns the Spearman rank correlation between x and y.
func Spearman(x, y []float64) float64 {
	if len(x) != len(y) || len(x) < 3 {
		return 0
	}
	rx, ry := rankAverage(x), rankAverage(y)
	n := float64(len(rx))
	mx, my := 0.0, 0.0
	for i := range rx {
		mx += rx[i]
		my += ry[i]
	}
	mx /= n
	my /= n
	sxy, sxx, syy := 0.0, 0.0, 0.0
	for i := range rx {
		dx, dy := rx[i]-mx, ry[i]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	if sxx == 0 || syy == 0 {
		return 0
	}
	return sxy / (sqrt(sxx) * sqrt(syy))
}

func sqrt(x float64) float64 {
	if x <= 0 {
		return 0
	}
	z := x
	for i := 0; i < 40; i++ {
		z = 0.5 * (z + x/z)
	}
	return z
}

// GeographyMetrics samples communities and compares how well lexical distance
// tracks travel cost versus straight-line distance.
func GeographyMetrics(p *Planet, sim *LanguageSim, sampleK int) (rhoTravel, rhoStraight float64, pairs int) {
	C := len(sim.Communities)
	if sampleK > C {
		sampleK = C
	}
	rng := NewRNG(p.Settings.Seed, "geography-sample")
	perm := rng.Perm(C)
	sample := perm[:sampleK]
	sort.Ints(sample)

	// Travel costs from each sampled community's cell.
	costs := make([][]float64, sampleK)
	for i, ci := range sample {
		dist := p.TravelCostsFrom(sim.Communities[ci].Cell)
		costs[i] = make([]float64, sampleK)
		for j, cj := range sample {
			costs[i][j] = dist[sim.Communities[cj].Cell]
		}
	}
	var travel, straight, lex []float64
	for i := 0; i < sampleK; i++ {
		for j := i + 1; j < sampleK; j++ {
			a, b := sample[i], sample[j]
			travel = append(travel, costs[i][j])
			straight = append(straight, p.Grid.DistKm(sim.Communities[a].Cell, sim.Communities[b].Cell))
			lex = append(lex, LexiconDist(sim.Communities[a].Words, sim.Communities[b].Words))
		}
	}
	return Spearman(lex, travel), Spearman(lex, straight), len(lex)
}
