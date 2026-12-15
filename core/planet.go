package core

import (
	"container/heap"
	"fmt"
	"math"
	"sort"
	"strconv"
)

// Biome classes used for climate colouring and terrain travel cost.
type Biome int

const (
	BiomeOcean Biome = iota
	BiomeIce
	BiomeTundra
	BiomeBoreal
	BiomeTemperateForest
	BiomeGrassland
	BiomeShrubland
	BiomeSavanna
	BiomeRainforest
	BiomeDesert
	BiomeAlpine
)

var biomeNames = []string{"ocean", "ice", "tundra", "boreal", "temperate_forest", "grassland", "shrubland", "savanna", "rainforest", "desert", "alpine"}

func (b Biome) String() string {
	if int(b) < 0 || int(b) >= len(biomeNames) {
		return "unknown"
	}
	return biomeNames[b]
}

// BiomeFromString maps a biome name back to its enum value.
func BiomeFromString(s string) Biome {
	for i, n := range biomeNames {
		if n == s {
			return Biome(i)
		}
	}
	return -1
}

// Plate is one tectonic plate with its rotation axis and relative speed.
type Plate struct {
	ID          int
	Axis        Vec3
	Speed       float64
	Continental bool
	SeedCell    int
}

// Settlement is a population centre. Settlements double as the language
// communities of the model.
type Settlement struct {
	Index      int
	Cell       int
	Score      float64
	Population int64
	Rank       int // 0 = largest
	Urban      bool
	Coastal    bool
	AtRiver    bool
	PlaceID    string
	Community  int // reserved
}

// Planet holds the output of the physical stages of the generator.
type Planet struct {
	Settings          Settings
	Grid              *Grid
	Plates            []Plate
	PlateOf           []int
	RawHeight         []float64
	SeaLevel          float64
	Land              []bool
	ElevKm            []float64
	DistToCollisionKm []float64
	CollisionEdges    int
	TempC             []float64
	Rain              []float64
	Moisture          []float64
	Biome             []Biome
	Flow              []float64
	River             []bool
	Down              []int
	Lake              []bool
	TravelFactor      []float64
	Slope             []float64
	Settlements       []Settlement
	CellAreaMean      float64
}

type pqItem struct {
	cell int
	val  float64
}

type minHeap []pqItem

func (h minHeap) Len() int { return len(h) }
func (h minHeap) Less(i, j int) bool {
	if h[i].val != h[j].val {
		return h[i].val < h[j].val
	}
	return h[i].cell < h[j].cell
}
func (h minHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x any)   { *h = append(*h, x.(pqItem)) }
func (h *minHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}

type maxHeap []pqItem

func (h maxHeap) Len() int { return len(h) }
func (h maxHeap) Less(i, j int) bool {
	if h[i].val != h[j].val {
		return h[i].val > h[j].val
	}
	return h[i].cell < h[j].cell
}
func (h maxHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *maxHeap) Push(x any)   { *h = append(*h, x.(pqItem)) }
func (h *maxHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}

// GeneratePlanet runs the physical stages of the generator: sphere, plates,
// height, sea level, climate, rivers and settlements.
func GeneratePlanet(s Settings) (*Planet, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	g, err := BuildGrid(s.CellsFreq)
	if err != nil {
		return nil, err
	}
	n := len(g.Cells)
	p := &Planet{Settings: s, Grid: g}
	p.SeaLevel = -1
	p.RawHeight = make([]float64, n)
	p.Land = make([]bool, n)
	p.ElevKm = make([]float64, n)
	p.DistToCollisionKm = make([]float64, n)
	p.TempC = make([]float64, n)
	p.Rain = make([]float64, n)
	p.Moisture = make([]float64, n)
	p.Biome = make([]Biome, n)
	p.Flow = make([]float64, n)
	p.River = make([]bool, n)
	p.Down = make([]int, n)
	p.Lake = make([]bool, n)
	p.TravelFactor = make([]float64, n)
	p.Slope = make([]float64, n)
	p.PlateOf = make([]int, n)
	for i := range p.Down {
		p.Down[i] = -1
		p.DistToCollisionKm[i] = math.Inf(1)
	}
	areaSum := 0.0
	for _, c := range g.Cells {
		areaSum += c.AreaKm2
	}
	p.CellAreaMean = areaSum / float64(n)

	if s.FlatControl {
		stageFlatControl(p)
	} else {
		stagePlates(p)
		stageHeight(p)
		stageSeaLevel(p)
		stageClimate(p)
		stageRivers(p)
		stageTravelFactors(p)
	}
	stageSettlements(p)
	return p, nil
}

// stageFlatControl builds the featureless control planet: all land, no
// mountains, no sea, uniform travel cost.
func stageFlatControl(p *Planet) {
	n := len(p.Grid.Cells)
	for i := 0; i < n; i++ {
		p.Land[i] = true
		p.RawHeight[i] = 0
		p.ElevKm[i] = 0
		p.Biome[i] = BiomeGrassland
		p.Rain[i] = 0.30
		p.Moisture[i] = 0.5
		p.TravelFactor[i] = 1.0
	}
	for i := 0; i < n; i++ {
		lat := p.Grid.Cells[i].Lat
		p.TempC[i] = 28 - 50*math.Pow(math.Abs(lat)/90, 1.4)
		if p.TempC[i] < 4 {
			p.Biome[i] = BiomeBoreal
		}
	}
	p.SeaLevel = -1
}

func stagePlates(p *Planet) {
	g := p.Grid
	n := len(g.Cells)
	s := p.Settings
	k := s.Plates
	if k > n {
		k = n
	}
	rng := NewRNG(s.Seed, "plates")
	seeds := make([]int, 0, k)
	minD := make([]float64, n)
	for i := range minD {
		minD[i] = math.Inf(1)
	}
	first := rng.Intn(n)
	seeds = append(seeds, first)
	update := func(src int) {
		for c := 0; c < n; c++ {
			if d := g.DistKm(c, src); d < minD[c] {
				minD[c] = d
			}
		}
	}
	update(first)
	for len(seeds) < k {
		best, bd := -1, -1.0
		for c := 0; c < n; c++ {
			if minD[c] > bd {
				bd = minD[c]
				best = c
			}
		}
		seeds = append(seeds, best)
		update(best)
	}

	p.PlateOf = make([]int, n)
	for i := range p.PlateOf {
		p.PlateOf[i] = -1
	}
	dist := make([]float64, n)
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	h := &minHeap{}
	for pi, sc := range seeds {
		dist[sc] = 0
		p.PlateOf[sc] = pi
		heap.Push(h, pqItem{sc, 0})
	}
	for h.Len() > 0 {
		it := heap.Pop(h).(pqItem)
		if it.val > dist[it.cell] {
			continue
		}
		for _, nb := range g.Cells[it.cell].Neigh {
			if p.PlateOf[nb] != -1 {
				continue
			}
			d := it.val + g.DistKm(it.cell, nb)*(0.55+0.9*HashFloat(s.Seed, "plate-edge", strconv.Itoa(minInt(it.cell, nb)), strconv.Itoa(maxInt(it.cell, nb)))) + 1e-9
			dist[nb] = d
			p.PlateOf[nb] = p.PlateOf[it.cell]
			heap.Push(h, pqItem{nb, d})
		}
	}

	// Plate rotation axes and speeds.
	p.Plates = make([]Plate, k)
	for i := 0; i < k; i++ {
		r := NewRNG(s.Seed, "plate-params", strconv.Itoa(i))
		z := 2*r.Float64() - 1
		phi := 2 * math.Pi * r.Float64()
		rad := math.Sqrt(math.Max(0, 1-z*z))
		axis := Vec3{rad * math.Cos(phi), z, rad * math.Sin(phi)}
		speed := (r.Float64() - 0.5) * 2.4
		p.Plates[i] = Plate{ID: i, Axis: axis, Speed: speed, SeedCell: seeds[i]}
	}
	// A minority of plates start continental.
	order := rng.Perm(k)
	nCont := int(math.Round(float64(k) * 0.38))
	if nCont < 1 {
		nCont = 1
	}
	for i := 0; i < nCont; i++ {
		p.Plates[order[i]].Continental = true
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type boundaryEdge struct {
	a, b int
	conv float64
}

func stageHeight(p *Planet) {
	g := p.Grid
	n := len(g.Cells)
	s := p.Settings

	// Relative convergence at every plate boundary.
	var edges []boundaryEdge
	vel := func(pl Plate, at Vec3) Vec3 {
		return Vec3{pl.Axis.X, pl.Axis.Y, pl.Axis.Z}.Scale(pl.Speed).Cross(at)
	}
	maxAbs := 0.0
	for c := 0; c < n; c++ {
		for _, nb := range g.Cells[c].Neigh {
			if nb <= c || p.PlateOf[nb] == p.PlateOf[c] {
				continue
			}
			mid := g.Cells[c].Pos.Add(g.Cells[nb].Pos).Norm()
			vA := vel(p.Plates[p.PlateOf[c]], mid)
			vB := vel(p.Plates[p.PlateOf[nb]], mid)
			normal := g.Cells[c].Pos.Sub(g.Cells[nb].Pos).Norm()
			conv := vB.Sub(vA).Dot(normal)
			if a := math.Abs(conv); a > maxAbs {
				maxAbs = a
			}
			edges = append(edges, boundaryEdge{c, nb, conv})
		}
	}
	uplInit := make([]float64, n)
	riftInit := make([]float64, n)
	for i := range edges {
		if maxAbs > 0 {
			edges[i].conv /= maxAbs
		}
		e := edges[i]
		if e.conv > 0.08 {
			p.CollisionEdges++
			if e.conv > uplInit[e.a] {
				uplInit[e.a] = e.conv
			}
			if e.conv > uplInit[e.b] {
				uplInit[e.b] = e.conv
			}
		} else if e.conv < -0.08 {
			r := -e.conv
			if r > riftInit[e.a] {
				riftInit[e.a] = r
			}
			if r > riftInit[e.b] {
				riftInit[e.b] = r
			}
		}
	}

	fade := s.UpliftFadeKm
	propagate := func(init []float64) []float64 {
		val := make([]float64, n)
		copy(val, init)
		h := &maxHeap{}
		for c := 0; c < n; c++ {
			if val[c] > 0 {
				heap.Push(h, pqItem{c, val[c]})
			}
		}
		for h.Len() > 0 {
			it := heap.Pop(h).(pqItem)
			if it.val < val[it.cell] {
				continue
			}
			for _, nb := range g.Cells[it.cell].Neigh {
				d := g.DistKm(it.cell, nb)
				if d >= fade {
					continue
				}
				cand := it.val * (1 - d/fade)
				if cand > val[nb] {
					val[nb] = cand
					heap.Push(h, pqItem{nb, cand})
				}
			}
		}
		return val
	}
	upl := propagate(uplInit)
	rift := propagate(riftInit)

	// Distance to the nearest colliding boundary.
	dist := make([]float64, n)
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	h := &minHeap{}
	for c := 0; c < n; c++ {
		if uplInit[c] > 0 {
			dist[c] = 0
			heap.Push(h, pqItem{c, 0})
		}
	}
	for h.Len() > 0 {
		it := heap.Pop(h).(pqItem)
		if it.val > dist[it.cell] {
			continue
		}
		for _, nb := range g.Cells[it.cell].Neigh {
			nd := it.val + g.DistKm(it.cell, nb)
			if nd < dist[nb] {
				dist[nb] = nd
				heap.Push(h, pqItem{nb, nd})
			}
		}
	}
	p.DistToCollisionKm = dist

	noiseSeed := HashUint64(s.Seed, "height-noise")
	for c := 0; c < n; c++ {
		base := -2.4
		if p.Plates[p.PlateOf[c]].Continental {
			base = 0.45
		}
		pos := g.Cells[c].Pos
		detail := 0.55*fbm3(noiseSeed, pos, 2.3, 4) + 0.12*fbm3(noiseSeed, pos, 7.5, 3)
		p.RawHeight[c] = base + 4.2*upl[c] - 1.4*rift[c] + detail
	}
}

func stageSeaLevel(p *Planet) {
	g := p.Grid
	n := len(g.Cells)
	s := p.Settings
	eligible := make([]int, 0, n)
	for c := 0; c < n; c++ {
		if math.Abs(g.Cells[c].Lat) <= s.MaxLandLat {
			eligible = append(eligible, c)
		}
	}
	landCount := int(math.Round(s.LandShare * float64(n)))
	if landCount > len(eligible) {
		landCount = len(eligible)
	}
	if landCount < 0 {
		landCount = 0
	}
	sort.Slice(eligible, func(i, j int) bool {
		a, b := eligible[i], eligible[j]
		if p.RawHeight[a] != p.RawHeight[b] {
			return p.RawHeight[a] > p.RawHeight[b]
		}
		return a < b
	})
	for i := 0; i < landCount; i++ {
		p.Land[eligible[i]] = true
	}
	if landCount > 0 {
		p.SeaLevel = p.RawHeight[eligible[landCount-1]]
	} else {
		p.SeaLevel = math.Inf(1)
	}
	for c := 0; c < n; c++ {
		if p.Land[c] {
			p.ElevKm[c] = math.Max(0, p.RawHeight[c]-p.SeaLevel)
		}
	}
}

// windDir returns the direction the prevailing wind blows toward at a cell
// (unit vector tangent to the sphere). Trade winds and polar easterlies blow
// westward; mid-latitude westerlies blow eastward.
func windDir(lat, lon float64) Vec3 {
	rad := lon * math.Pi / 180
	east := Vec3{-math.Sin(rad), 0, math.Cos(rad)}
	al := math.Abs(lat)
	if al < 30 || al >= 60 {
		return east.Scale(-1)
	}
	return east
}

func stageClimate(p *Planet) {
	g := p.Grid
	n := len(g.Cells)
	s := p.Settings
	noiseSeed := HashUint64(s.Seed, "climate-noise")
	hasOcean := false
	for c := 0; c < n; c++ {
		if !p.Land[c] {
			hasOcean = true
			break
		}
	}
	for c := 0; c < n; c++ {
		lat := g.Cells[c].Lat
		tLat := 28 - 50*math.Pow(math.Abs(lat)/90, 1.4)
		tLat += 1.2 * fbm3(noiseSeed, g.Cells[c].Pos, 2.0, 2)
		elev := p.ElevKm[c]
		if !p.Land[c] {
			elev = 0
		}
		p.TempC[c] = tLat - s.LapseRate*elev
		if p.Land[c] {
			p.Moisture[c] = 0.5
		} else {
			p.Moisture[c] = 1.0
		}
	}
	if hasOcean {
		// Upwind-to-downwind sweep order. Wind is zonal per latitude band.
		ord := make([]int, n)
		for i := range ord {
			ord[i] = i
		}
		key := make([]float64, n)
		for c := 0; c < n; c++ {
			cl := g.Cells[c]
			key[c] = cl.Pos.Dot(windDir(cl.Lat, cl.Lon))
		}
		sort.Slice(ord, func(i, j int) bool {
			if key[ord[i]] != key[ord[j]] {
				return key[ord[i]] > key[ord[j]]
			}
			return ord[i] < ord[j]
		})
		for sweep := 0; sweep < 30; sweep++ {
			for _, c := range ord {
				if !p.Land[c] {
					p.Moisture[c] = 1.0
					p.Rain[c] = 0
					continue
				}
				cl := g.Cells[c]
				w := windDir(cl.Lat, cl.Lon)
				sumM, sumH, cnt := 0.0, 0.0, 0
				for _, nb := range cl.Neigh {
					ncl := g.Cells[nb]
					rel := ncl.Pos.Sub(cl.Pos)
					if rel.Dot(w) > 0.03 {
						sumM += p.Moisture[nb]
						sumH += p.RawHeight[nb]
						cnt++
					}
				}
				minM := 1.0
				lift := 0.0
				if cnt > 0 {
					minM = sumM / float64(cnt)
					lift = math.Max(0, (p.RawHeight[c]-sumH/float64(cnt))/1.0) // km
				}
				heat := math.Max(p.TempC[c], 0)
				frac := 0.03 + 0.006*heat + 1.9*lift
				frac = clamp(frac, 0.01, 0.92)
				rain := minM * frac
				p.Rain[c] = rain
				p.Moisture[c] = math.Max(0.02, minM-rain)
			}
		}
	} else {
		for c := 0; c < n; c++ {
			if p.Land[c] {
				p.Rain[c] = 0.25
			}
		}
	}
	// Biomes.
	for c := 0; c < n; c++ {
		if !p.Land[c] {
			p.Biome[c] = BiomeOcean
			continue
		}
		t := p.TempC[c]
		r := p.Rain[c]
		e := p.ElevKm[c]
		switch {
		case t < -10:
			p.Biome[c] = BiomeIce
		case t < -2:
			p.Biome[c] = BiomeTundra
		case e > 2.4 || (e > s.MountainElevKm && t < 6):
			p.Biome[c] = BiomeAlpine
		case t < 5:
			if r > 0.08 {
				p.Biome[c] = BiomeBoreal
			} else {
				p.Biome[c] = BiomeTundra
			}
		case t >= 18:
			switch {
			case r < 0.07:
				p.Biome[c] = BiomeDesert
			case r < 0.15:
				p.Biome[c] = BiomeShrubland
			case r < 0.30:
				p.Biome[c] = BiomeSavanna
			default:
				p.Biome[c] = BiomeRainforest
			}
		default:
			switch {
			case r < 0.07:
				p.Biome[c] = BiomeDesert
			case r < 0.16:
				p.Biome[c] = BiomeShrubland
			case r < 0.27:
				p.Biome[c] = BiomeGrassland
			default:
				p.Biome[c] = BiomeTemperateForest
			}
		}
	}
}

func stageRivers(p *Planet) {
	g := p.Grid
	n := len(g.Cells)
	s := p.Settings
	filled := make([]float64, n)
	visited := make([]bool, n)
	h := &minHeap{}
	for c := 0; c < n; c++ {
		filled[c] = p.RawHeight[c]
		if !p.Land[c] {
			visited[c] = true
			heap.Push(h, pqItem{c, filled[c]})
		}
	}
	if h.Len() == 0 {
		return // no ocean: the control planet has no rivers
	}
	order := make([]int, 0, n)
	eps := 2e-5
	for h.Len() > 0 {
		it := heap.Pop(h).(pqItem)
		c := it.cell
		order = append(order, c)
		for _, nb := range g.Cells[c].Neigh {
			if visited[nb] {
				continue
			}
			visited[nb] = true
			f := p.RawHeight[nb]
			if filled[c]+eps > f {
				f = filled[c] + eps
			}
			filled[nb] = f
			p.Down[nb] = c
			if f > p.RawHeight[nb]+0.0005 {
				p.Lake[nb] = true
			}
			heap.Push(h, pqItem{nb, f})
		}
	}
	// Accumulate flow from high to low.
	for i := len(order) - 1; i >= 0; i-- {
		c := order[i]
		if p.Land[c] {
			contrib := p.Rain[c] * g.Cells[c].AreaKm2
			if contrib < 0.02*g.Cells[c].AreaKm2 {
				contrib = 0.02 * g.Cells[c].AreaKm2
			}
			p.Flow[c] += contrib
		}
		if d := p.Down[c]; d >= 0 {
			p.Flow[d] += p.Flow[c]
		}
	}
	threshold := 1.9 * p.CellAreaMean
	for c := 0; c < n; c++ {
		if p.Land[c] && !p.Lake[c] && p.Flow[c] > threshold {
			p.River[c] = true
		}
	}
	_ = s
}

var biomeTravel = map[Biome]float64{
	BiomeRainforest:      1.35,
	BiomeSavanna:         1.00,
	BiomeGrassland:       0.95,
	BiomeShrubland:       1.15,
	BiomeTemperateForest: 1.25,
	BiomeBoreal:          1.50,
	BiomeDesert:          2.50,
	BiomeTundra:          1.80,
	BiomeIce:             2.40,
	BiomeAlpine:          2.40,
	BiomeOcean:           2.80,
}

func stageTravelFactors(p *Planet) {
	g := p.Grid
	n := len(g.Cells)
	for c := 0; c < n; c++ {
		// Mean slope in km/km to the cell's neighbours.
		slope := 0.0
		for _, nb := range g.Cells[c].Neigh {
			d := g.DistKm(c, nb)
			if d > 0 {
				slope += math.Abs(p.RawHeight[nb]-p.RawHeight[c]) / d
			}
		}
		if len(g.Cells[c].Neigh) > 0 {
			slope /= float64(len(g.Cells[c].Neigh))
		}
		p.Slope[c] = slope
		if !p.Land[c] {
			p.TravelFactor[c] = 2.8
			continue
		}
		f := biomeTravel[p.Biome[c]] + 0.85*p.ElevKm[c] + 5.0*slope
		p.TravelFactor[c] = f
	}
}

// EdgeCost returns the travel cost (km-equivalents) of crossing the edge
// between neighbouring cells a and b. Both languages and countries use it.
func (p *Planet) EdgeCost(a, b int) float64 {
	d := p.Grid.DistKm(a, b)
	if p.Settings.FlatControl {
		return d
	}
	la, lb := p.Land[a], p.Land[b]
	switch {
	case !la && !lb:
		return d * 2.8
	case la != lb:
		return d * 1.4
	default:
		f := 0.5 * (p.TravelFactor[a] + p.TravelFactor[b])
		if p.River[a] || p.River[b] {
			f *= 0.58
		}
		return d * f
	}
}

// DijkstraFromCell runs single-source Dijkstra over the full cell graph and
// returns distances and predecessors (-1 at the source).
func (p *Planet) DijkstraFromCell(src int) (dist []float64, pred []int) {
	n := len(p.Grid.Cells)
	dist = make([]float64, n)
	pred = make([]int, n)
	for i := range dist {
		dist[i] = math.Inf(1)
		pred[i] = -1
	}
	dist[src] = 0
	h := &minHeap{}
	heap.Push(h, pqItem{src, 0})
	for h.Len() > 0 {
		it := heap.Pop(h).(pqItem)
		if it.val > dist[it.cell] {
			continue
		}
		for _, nb := range p.Grid.Cells[it.cell].Neigh {
			nd := it.val + p.EdgeCost(it.cell, nb)
			if nd < dist[nb]-1e-12 {
				dist[nb] = nd
				pred[nb] = it.cell
				heap.Push(h, pqItem{nb, nd})
			}
		}
	}
	return
}

// MultiSource runs multi-source Dijkstra. sources lists the starting cell for
// each label. Cells with allowed[c]==false are neither entered nor expanded
// (pass nil for the whole graph). It returns the distance to the nearest
// source and the index into sources that reached each cell (-1 if unreachable).
func (p *Planet) MultiSource(sources []int, allowed []bool) (dist []float64, owner []int) {
	n := len(p.Grid.Cells)
	dist = make([]float64, n)
	owner = make([]int, n)
	for i := range dist {
		dist[i] = math.Inf(1)
		owner[i] = -1
	}
	h := &minHeap{}
	for li, c := range sources {
		if allowed != nil && !allowed[c] {
			continue
		}
		dist[c] = 0
		owner[c] = li
		heap.Push(h, pqItem{c, 0})
	}
	for h.Len() > 0 {
		it := heap.Pop(h).(pqItem)
		if it.val > dist[it.cell] {
			continue
		}
		for _, nb := range p.Grid.Cells[it.cell].Neigh {
			if allowed != nil && !allowed[nb] {
				continue
			}
			nd := it.val + p.EdgeCost(it.cell, nb)
			if nd < dist[nb]-1e-12 {
				dist[nb] = nd
				owner[nb] = owner[it.cell]
				heap.Push(h, pqItem{nb, nd})
			}
		}
	}
	return
}

// stageSettlements scores land cells and picks well-spaced settlements, then
// gives them a Zipf (rank-size) population.
func stageSettlements(p *Planet) {
	g := p.Grid
	n := len(g.Cells)
	s := p.Settings
	target := s.Settlements
	if target > n {
		target = n
	}
	rng := NewRNG(s.Seed, "settlement-score")
	noiseSeed := HashUint64(s.Seed, "settlement-noise")
	scores := make([]float64, n)
	for c := 0; c < n; c++ {
		if !p.Land[c] {
			scores[c] = -1
			continue
		}
		cl := g.Cells[c]
		coastal := false
		for _, nb := range cl.Neigh {
			if !p.Land[nb] {
				coastal = true
				break
			}
		}
		water := 0.0
		if p.River[c] {
			water = 0.45 + 0.2*math.Min(1, p.Flow[c]/(20*p.CellAreaMean))
		} else if p.Lake[c] {
			water = 0.3
		}
		if coastal {
			water = math.Max(water, 0.4) + 0.15
		}
		comfort := clamp(1-math.Abs(p.TempC[c]-19)/24, 0, 1)
		rainComfort := math.Exp(-math.Pow((p.Rain[c]-0.24)/0.17, 2))
		flatness := 1.0 / (1.0 + 25.0*p.Slope[c])
		harbour := 0.0
		if coastal {
			harbour = 0.2
		}
		noise := fbm3(noiseSeed, cl.Pos, 9.0, 2)
		sc := 0.30*water + 0.24*comfort + 0.20*rainComfort + 0.20*flatness + harbour*0.10 + 0.05*noise + 0.02*rng.Float64()
		switch p.Biome[c] {
		case BiomeIce:
			sc *= 0.2
		case BiomeTundra, BiomeAlpine:
			sc *= 0.55
		case BiomeDesert:
			sc *= 0.6
		}
		scores[c] = sc
	}
	order := make([]int, 0, n)
	for c := 0; c < n; c++ {
		if p.Land[c] {
			order = append(order, c)
		}
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if scores[a] != scores[b] {
			return scores[a] > scores[b]
		}
		return a < b
	})

	// Greedy spacing with a lat/lon bucket index, binary-searching the
	// largest minimum spacing that still yields at least `target` picks.
	pick := func(minDistKm float64) []int {
		deg := minDistKm / 111.0
		if deg < 1e-6 {
			deg = 1e-6
		}
		type bucket struct{ x, y int }
		byBucket := map[bucket][]int{}
		picks := make([]int, 0, target)
		for _, c := range order {
			cl := g.Cells[c]
			bx := int(math.Floor(cl.Lon / deg))
			byBk := int(math.Floor(cl.Lat / deg))
			ok := true
		check:
			for dx := -1; dx <= 1; dx++ {
				for dy := -1; dy <= 1; dy++ {
					for _, pc := range byBucket[bucket{bx + dx, byBk + dy}] {
						if AngleKm(cl.Pos, g.Cells[pc].Pos) < minDistKm {
							ok = false
							break check
						}
					}
				}
			}
			if !ok {
				continue
			}
			byBucket[bucket{bx, byBk}] = append(byBucket[bucket{bx, byBk}], c)
			picks = append(picks, c)
			if len(picks) >= target {
				break
			}
		}
		return picks
	}
	lo, hi := 0.0, math.Pi*EarthRadiusKm
	var best []int
	if len(order) <= target {
		best = append(best, order...)
	} else {
		for iter := 0; iter < 28; iter++ {
			mid := (lo + hi) / 2
			pk := pick(mid)
			if len(pk) >= target {
				best = pk
				lo = mid
			} else {
				hi = mid
			}
		}
		if len(best) < target {
			best = pick(lo)
		}
	}
	if len(best) > target {
		best = best[:target]
	}
	sort.Slice(best, func(i, j int) bool {
		if scores[best[i]] != scores[best[j]] {
			return scores[best[i]] > scores[best[j]]
		}
		return best[i] < best[j]
	})

	cnt := len(best)
	totalPop := s.PopulationTotal
	if totalPop <= 0 {
		totalPop = 4e8 * float64(cnt) / 3000.0
	}
	if totalPop <= 0 {
		totalPop = 1e6
	}
	weights := make([]float64, cnt)
	sumW := 0.0
	for i := 0; i < cnt; i++ {
		weights[i] = math.Pow(float64(i)+5, -1.15)
		sumW += weights[i]
	}
	p.Settlements = make([]Settlement, cnt)
	for i, c := range best {
		pop := int64(math.Round(totalPop * weights[i] / sumW))
		if pop < 200 {
			pop = 200
		}
		coastal, atRiver := false, p.River[c]
		for _, nb := range g.Cells[c].Neigh {
			if !p.Land[nb] {
				coastal = true
				break
			}
		}
		p.Settlements[i] = Settlement{
			Index:      i,
			Cell:       c,
			Score:      scores[c],
			Population: pop,
			Rank:       i,
			Urban:      pop >= 20000,
			Coastal:    coastal,
			AtRiver:    atRiver,
		}
	}
}

// TravelCostsFrom computes exact travel costs from one cell to all cells.
// It is a convenience alias used by tests and the geography checks.
func (p *Planet) TravelCostsFrom(src int) []float64 {
	d, _ := p.DijkstraFromCell(src)
	return d
}

// LandShareActual returns the fraction of cells above sea level.
func (p *Planet) LandShareActual() float64 {
	n := 0
	for _, l := range p.Land {
		if l {
			n++
		}
	}
	return float64(n) / float64(len(p.Land))
}

// Fractional error helper used in messages.
func fmtPct(v float64) string { return fmt.Sprintf("%.1f%%", v*100) }
