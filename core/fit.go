package core

// Fit carves a fictional country out of the world whose administrative tree
// has exactly the shape of a given one (for example a real country's
// boundary hierarchy, passed in as anonymous keys only). Every input node gets
// an Earth-2 id, a code, a name in the local language, a polygon and a
// representative point. A region of land is cut into small pixels and the
// pixels are split down the tree by recursive bisection with noisy cut lines,
// so every node gets exactly its share of the land and shapes look organic.
//
// The fit sees only keys, parents, level names and optional weights: no real
// names or codes. The caller keeps the key -> real boundary map.

import (
	"container/heap"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
)

// FitInputNode is one row of the input tree.
type FitInputNode struct {
	Key        string  `json:"key"`
	Parent     string  `json:"parent"`
	Level      string  `json:"level"`
	Weight     float64 `json:"weight,omitempty"`     // relative land area of a leaf; default 1
	Population int64   `json:"population,omitempty"` // optional, carried through and summed
}

// FitOptions controls where and how the tree is fitted.
type FitOptions struct {
	Name          string  // short fit name, used in ids and codes
	Country       string  // Earth-2 country id to carve from; "" picks one
	AreaKm2       float64 // land area of the fitted country; 0 = the whole country
	PixelKm       float64 // pixel size; 0 = automatic (about 24 pixels per leaf)
	TenantID      string  // DIGIT tenant id for the boundary files
	HierarchyType string  // DIGIT hierarchy type
	Locale        string  // localisation locale, e.g. en_NG
}

// FitNode is one fitted boundary.
type FitNode struct {
	Key        string     `json:"key"`
	ID         string     `json:"id"`
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	Level      string     `json:"level"`
	Depth      int        `json:"depth"`
	Parent     string     `json:"parent"`    // parent key
	ParentID   string     `json:"parent_id"` // parent Earth-2 id
	Language   string     `json:"language"`
	Centre     [2]float64 `json:"centre"` // representative point [lon, lat], inside the node
	AreaKm2    float64    `json:"area_km2"`
	Population int64      `json:"population,omitempty"`
	Leaf       bool       `json:"leaf"`
	// Start and End index the node's pixels in the fit's pixel table: a
	// node's pixels are the contiguous range [Start, End).
	Start int `json:"start"`
	End   int `json:"end"`

	parent   int
	children []int
	weight   float64
	leaves   int
	comm     int
}

// Fit is the fitted country.
type Fit struct {
	Opts      FitOptions
	WorldSeed string
	Country   string   // Earth-2 country the region was carved from
	Levels    []string // level names, root first
	Nodes     []FitNode
	Proj      Projection
	PixelKm   float64
	W, H      int
	X0, Y0    float64 // km of the lower-left corner of pixel (0,0)
	Label     []int32 // leaf node index per pixel, -1 outside (row 0 = south)
	Order     []int32 // in-region pixels, grouped so each node is a contiguous range
	Languages []string
}

// Projection is an azimuthal equidistant projection around a centre point;
// distortion is small over a country-sized region.
type Projection struct {
	CentreLon, CentreLat float64
	c, e, n              Vec3
}

// NewProjection builds the projection centred on lon, lat.
func NewProjection(lon, lat float64) Projection {
	c := LatLonToVec(lat, lon)
	up := Vec3{0, 1, 0}
	e := up.Cross(c)
	if e.Len() < 1e-9 {
		e = Vec3{0, 0, 1}
	}
	e = e.Norm()
	// make e point east: d/dlon of the position
	east := LatLonToVec(lat, lon+0.01).Sub(c)
	if east.Dot(e) < 0 {
		e = e.Scale(-1)
	}
	n := c.Cross(e).Norm()
	if n.Y < 0 && math.Abs(lat) < 89 {
		n = n.Scale(-1)
	}
	return Projection{CentreLon: lon, CentreLat: lat, c: c, e: e, n: n}
}

// Forward maps lon, lat to x, y in km.
func (p Projection) Forward(lon, lat float64) (x, y float64) {
	v := LatLonToVec(lat, lon)
	cosd := clamp(v.Dot(p.c), -1, 1)
	d := math.Acos(cosd) * EarthRadiusKm
	ex, ny := v.Dot(p.e), v.Dot(p.n)
	l := math.Hypot(ex, ny)
	if l < 1e-15 {
		return 0, 0
	}
	return d * ex / l, d * ny / l
}

// Inverse maps x, y in km to lon, lat.
func (p Projection) Inverse(x, y float64) (lon, lat float64) {
	r := math.Hypot(x, y)
	if r < 1e-12 {
		return p.CentreLon, p.CentreLat
	}
	a := r / EarthRadiusKm
	dir := p.e.Scale(x / r).Add(p.n.Scale(y / r))
	v := p.c.Scale(math.Cos(a)).Add(dir.Scale(math.Sin(a)))
	lat, lon = VecToLatLon(v)
	return lon, lat
}

// RunFit fits the tree onto the world.
func RunFit(w *World, in []FitInputNode, o FitOptions) (*Fit, error) {
	if o.Name == "" {
		o.Name = "fit"
	}
	if o.Locale == "" {
		o.Locale = "en_NG"
	}
	if o.HierarchyType == "" {
		o.HierarchyType = "ADMIN"
	}
	f := &Fit{Opts: o, WorldSeed: w.Settings.Seed}
	if err := f.buildTree(in); err != nil {
		return nil, err
	}
	if err := f.pickRegion(w); err != nil {
		return nil, err
	}
	if err := f.partition(); err != nil {
		return nil, err
	}
	f.cleanFragments()
	f.summarise()
	f.name(w)
	return f, nil
}

// buildTree validates the input and links the nodes.
func (f *Fit) buildTree(in []FitInputNode) error {
	if len(in) == 0 {
		return fmt.Errorf("empty tree")
	}
	idx := map[string]int{}
	for i, r := range in {
		if r.Key == "" {
			return fmt.Errorf("row %d: empty key", i+1)
		}
		if _, dup := idx[r.Key]; dup {
			return fmt.Errorf("row %d: duplicate key %q", i+1, r.Key)
		}
		if r.Level == "" {
			return fmt.Errorf("row %d: empty level", i+1)
		}
		if r.Weight < 0 {
			return fmt.Errorf("row %d: negative weight", i+1)
		}
		idx[r.Key] = i
	}
	f.Nodes = make([]FitNode, len(in))
	root := -1
	for i, r := range in {
		n := FitNode{Key: r.Key, Parent: r.Parent, Level: r.Level, Population: r.Population, parent: -1, weight: r.Weight}
		if r.Parent == "" {
			if root >= 0 {
				return fmt.Errorf("more than one root (%q and %q)", in[root].Key, r.Key)
			}
			root = i
		} else {
			pi, ok := idx[r.Parent]
			if !ok {
				return fmt.Errorf("row %d: parent %q not found", i+1, r.Parent)
			}
			n.parent = pi
		}
		f.Nodes[i] = n
	}
	if root < 0 {
		return fmt.Errorf("no root (a row with an empty parent)")
	}
	for i := range f.Nodes {
		if p := f.Nodes[i].parent; p >= 0 {
			f.Nodes[p].children = append(f.Nodes[p].children, i)
		}
	}
	// stable child order: by key, so the input row order does not matter
	for i := range f.Nodes {
		ch := f.Nodes[i].children
		sort.Slice(ch, func(a, b int) bool { return f.Nodes[ch[a]].Key < f.Nodes[ch[b]].Key })
	}
	// depth, levels, cycles
	seen := 0
	levelAt := map[int]string{}
	var walk func(i, d int) error
	walk = func(i, d int) error {
		seen++
		n := &f.Nodes[i]
		n.Depth = d
		if l, ok := levelAt[d]; ok && l != n.Level {
			return fmt.Errorf("depth %d has two level names (%q and %q); each level must sit at one depth", d, l, n.Level)
		}
		levelAt[d] = n.Level
		if len(n.children) == 0 {
			n.Leaf = true
			n.leaves = 1
			if n.weight == 0 {
				n.weight = 1
			}
			return nil
		}
		wsum, pop := 0.0, int64(0)
		for _, c := range n.children {
			if err := walk(c, d+1); err != nil {
				return err
			}
			n.leaves += f.Nodes[c].leaves
			wsum += f.Nodes[c].weight
			pop += f.Nodes[c].Population
		}
		n.weight = wsum
		if n.Population == 0 {
			n.Population = pop
		}
		return nil
	}
	if err := walk(root, 0); err != nil {
		return err
	}
	if seen != len(f.Nodes) {
		return fmt.Errorf("%d rows are not reachable from the root (cycle?)", len(f.Nodes)-seen)
	}
	f.Levels = make([]string, len(levelAt))
	for d, l := range levelAt {
		f.Levels[d] = l
	}
	for d, l := range f.Levels {
		for d2 := 0; d2 < d; d2++ {
			if f.Levels[d2] == l {
				return fmt.Errorf("level %q appears at two depths", l)
			}
		}
	}
	return nil
}

func (f *Fit) root() int {
	for i := range f.Nodes {
		if f.Nodes[i].parent < 0 {
			return i
		}
	}
	return -1
}

// pickRegion chooses the land to carve, builds the projection and the pixel
// mask.
func (f *Fit) pickRegion(w *World) error {
	p := w.Planet
	nCountries := 0
	for _, pl := range w.Places {
		if pl.Level == LevelCountry {
			nCountries++
		}
	}
	if len(w.CellCountry) != len(p.Grid.Cells) {
		return fmt.Errorf("world has no country map")
	}
	landArea := make([]float64, nCountries)
	for c, cell := range p.Grid.Cells {
		if p.Land[c] {
			landArea[w.CellCountry[c]] += cell.AreaKm2
		}
	}
	ci := -1
	if f.Opts.Country != "" {
		for i := 0; i < nCountries; i++ {
			if w.Places[i].ID == f.Opts.Country {
				ci = i
			}
		}
		if ci < 0 {
			return fmt.Errorf("country %q not in this world", f.Opts.Country)
		}
	} else {
		// smallest country that holds the requested area, else the largest
		best, bestArea := -1, math.Inf(1)
		for i := 0; i < nCountries; i++ {
			if landArea[i] >= f.Opts.AreaKm2*1.15 && landArea[i] < bestArea {
				best, bestArea = i, landArea[i]
			}
		}
		if best < 0 {
			for i := 0; i < nCountries; i++ {
				if best < 0 || landArea[i] > landArea[best] {
					best = i
				}
			}
		}
		ci = best
	}
	f.Country = w.Places[ci].ID
	target := f.Opts.AreaKm2
	if target <= 0 || target > landArea[ci] {
		target = landArea[ci]
	}

	// grow from the capital through land cells of the country, nearest first
	capLon, capLat := w.Places[ci].Centre[0], w.Places[ci].Centre[1]
	capV := LatLonToVec(capLat, capLon)
	start := -1
	bestD := math.Inf(1)
	for c, cell := range p.Grid.Cells {
		if p.Land[c] && w.CellCountry[c] == ci {
			if d := AngleKm(capV, cell.Pos); d < bestD {
				start, bestD = c, d
			}
		}
	}
	if start < 0 {
		return fmt.Errorf("country %s has no land", f.Country)
	}
	inRegion := map[int]bool{}
	var region []int
	area := 0.0
	h := &minHeap{}
	push := func(c int) { heap.Push(h, pqItem{cell: c, val: AngleKm(capV, p.Grid.Cells[c].Pos)}) }
	queued := map[int]bool{start: true}
	push(start)
	for len(*h) > 0 && area < target {
		it := heap.Pop(h).(pqItem)
		c := it.cell
		inRegion[c] = true
		region = append(region, c)
		area += p.Grid.Cells[c].AreaKm2
		for _, nb := range p.Grid.Cells[c].Neigh {
			if !queued[nb] && p.Land[nb] && w.CellCountry[nb] == ci {
				queued[nb] = true
				push(nb)
			}
		}
	}
	// projection centre: area-weighted centroid of the region
	var acc Vec3
	for _, c := range region {
		acc = acc.Add(p.Grid.Cells[c].Pos.Scale(p.Grid.Cells[c].AreaKm2))
	}
	clat, clon := VecToLatLon(acc.Norm())
	f.Proj = NewProjection(clon, clat)

	// candidates for the nearest-cell test: the region and two rings around it
	cand := map[int]bool{}
	for _, c := range region {
		cand[c] = true
	}
	for ring := 0; ring < 2; ring++ {
		var add []int
		for c := range cand {
			for _, nb := range p.Grid.Cells[c].Neigh {
				if !cand[nb] {
					add = append(add, nb)
				}
			}
		}
		for _, c := range add {
			cand[c] = true
		}
	}
	type cpt struct {
		x, y float64
		in   bool
	}
	var pts []cpt
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	spacing := 0.0
	for _, c := range sortedCells(cand) {
		cell := p.Grid.Cells[c]
		x, y := f.Proj.Forward(cell.Lon, cell.Lat)
		pts = append(pts, cpt{x, y, inRegion[c]})
		if inRegion[c] {
			minX, minY = math.Min(minX, x), math.Min(minY, y)
			maxX, maxY = math.Max(maxX, x), math.Max(maxY, y)
			spacing += math.Sqrt(cell.AreaKm2)
		}
	}
	spacing /= float64(len(region))
	minX, minY, maxX, maxY = minX-spacing, minY-spacing, maxX+spacing, maxY+spacing

	px := f.Opts.PixelKm
	root := f.root()
	if px <= 0 {
		px = math.Sqrt(area / (float64(f.Nodes[root].leaves) * 24))
		px = math.Max(px, 0.05)
	}
	f.PixelKm = px
	f.W = int(math.Ceil((maxX - minX) / px))
	f.H = int(math.Ceil((maxY - minY) / px))
	if int64(f.W)*int64(f.H) > 60_000_000 {
		return fmt.Errorf("pixel grid %dx%d too large; raise -pixel-km or lower -area-km2", f.W, f.H)
	}
	f.X0, f.Y0 = minX, minY

	// bucket the cell centres
	bs := spacing
	bw := int(math.Ceil((maxX-minX)/bs)) + 1
	bh := int(math.Ceil((maxY-minY)/bs)) + 1
	buckets := make([][]int32, bw*bh)
	for i, pt := range pts {
		bx, by := int((pt.x-minX)/bs), int((pt.y-minY)/bs)
		if bx < 0 || by < 0 || bx >= bw || by >= bh {
			continue
		}
		buckets[by*bw+bx] = append(buckets[by*bw+bx], int32(i))
	}
	seed := HashUint64(f.WorldSeed, "fit-coast", f.Opts.Name)
	amp := 0.45 * spacing
	f.Label = make([]int32, f.W*f.H)
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			cx := minX + (float64(x)+0.5)*px
			cy := minY + (float64(y)+0.5)*px
			// warp the lookup point so borders and coasts are not hexagons
			wx := cx + amp*noise2(seed, cx/spacing*1.3, cy/spacing*1.3)
			wy := cy + amp*noise2(seed^0x5bd1e995, cx/spacing*1.3, cy/spacing*1.3)
			bx, by := int((wx-minX)/bs), int((wy-minY)/bs)
			best, bd := -1, math.Inf(1)
			for r := 1; r <= 2 && best < 0; r++ {
				for dy := -r; dy <= r; dy++ {
					for dx := -r; dx <= r; dx++ {
						xx, yy := bx+dx, by+dy
						if xx < 0 || yy < 0 || xx >= bw || yy >= bh {
							continue
						}
						for _, i := range buckets[yy*bw+xx] {
							d := (pts[i].x-wx)*(pts[i].x-wx) + (pts[i].y-wy)*(pts[i].y-wy)
							if d < bd {
								best, bd = int(i), d
							}
						}
					}
				}
			}
			if best >= 0 && pts[best].in {
				f.Label[y*f.W+x] = 0
			} else {
				f.Label[y*f.W+x] = -1
			}
		}
	}
	return nil
}

func sortedCells(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for c := range m {
		out = append(out, c)
	}
	sort.Ints(out)
	return out
}

// noise2 is smooth 2D fractal value noise in about [-1, 1].
func noise2(seed uint64, x, y float64) float64 {
	sum, amp, norm, fr := 0.0, 1.0, 0.0, 1.0
	for o := 0; o < 4; o++ {
		sum += amp * valueNoise3(seed+uint64(o)*0x9E3779B97F4A7C15, x*fr, y*fr, 0.5)
		norm += amp
		amp *= 0.5
		fr *= 2.1
	}
	return sum / norm
}

// partition splits the region's pixels down the tree.
func (f *Fit) partition() error {
	var pix []int32
	for i, l := range f.Label {
		if l == 0 {
			pix = append(pix, int32(i))
		}
	}
	root := f.root()
	if len(pix) < f.Nodes[root].leaves {
		return fmt.Errorf("only %d pixels for %d leaves; lower -pixel-km", len(pix), f.Nodes[root].leaves)
	}
	f.Order = make([]int32, 0, len(pix))
	return f.assign(root, pix)
}

// assign gives pix to node i and recurses into its children.
func (f *Fit) assign(i int, pix []int32) error {
	n := &f.Nodes[i]
	n.Start = len(f.Order)
	if n.Leaf {
		// keep pixel order deterministic inside a leaf
		sort.Slice(pix, func(a, b int) bool { return pix[a] < pix[b] })
		for _, p := range pix {
			f.Label[p] = int32(i)
		}
		f.Order = append(f.Order, pix...)
		n.End = len(f.Order)
		return nil
	}
	targets, err := allocate(len(pix), f.childWeights(i), f.childMins(i))
	if err != nil {
		return fmt.Errorf("node %s: %v", n.Key, err)
	}
	if err := f.bisect(n.Key, f.Nodes[i].children, targets, pix, 0); err != nil {
		return err
	}
	f.Nodes[i].End = len(f.Order)
	return nil
}

func (f *Fit) childWeights(i int) []float64 {
	ch := f.Nodes[i].children
	out := make([]float64, len(ch))
	for k, c := range ch {
		out[k] = f.Nodes[c].weight
	}
	return out
}

func (f *Fit) childMins(i int) []int {
	ch := f.Nodes[i].children
	out := make([]int, len(ch))
	for k, c := range ch {
		out[k] = f.Nodes[c].leaves
	}
	return out
}

// allocate splits total into parts proportional to weights, each at least
// its minimum, using largest remainders.
func allocate(total int, weights []float64, mins []int) ([]int, error) {
	out := make([]int, len(weights))
	need := 0
	for k := range mins {
		need += mins[k]
	}
	if need > total {
		return nil, fmt.Errorf("%d pixels for %d leaves; lower -pixel-km", total, need)
	}
	// water-fill: parts whose proportional share is below their minimum get
	// the minimum; the rest share what is left
	fixed := make([]bool, len(weights))
	for {
		rest, wsum := total, 0.0
		for k := range weights {
			if fixed[k] {
				rest -= mins[k]
			} else {
				wsum += weights[k]
			}
		}
		changed := false
		for k := range weights {
			if !fixed[k] && wsum > 0 && float64(rest)*weights[k]/wsum < float64(mins[k]) {
				fixed[k] = true
				changed = true
			}
		}
		if changed {
			continue
		}
		type rem struct {
			k int
			r float64
		}
		var rems []rem
		used := 0
		for k := range weights {
			if fixed[k] {
				out[k] = mins[k]
			} else {
				share := float64(rest) * weights[k] / wsum
				out[k] = int(math.Floor(share))
				rems = append(rems, rem{k, share - math.Floor(share)})
			}
			used += out[k]
		}
		sort.SliceStable(rems, func(a, b int) bool { return rems[a].r > rems[b].r })
		for j := 0; used < total; j++ {
			out[rems[j%len(rems)].k]++
			used++
		}
		return out, nil
	}
}

// bisect splits pix between the children (in order) by recursive bisection
// along the longer axis, with a noisy cut line.
func (f *Fit) bisect(salt string, children []int, targets []int, pix []int32, depth int) error {
	if len(children) == 1 {
		return f.assign(children[0], pix)
	}
	total := 0
	for _, t := range targets {
		total += t
	}
	// split the child list where the running sum is closest to half
	k, run, bestDiff := 1, 0, math.Inf(1)
	for j := 0; j < len(children)-1; j++ {
		run += targets[j]
		if d := math.Abs(float64(run) - float64(total)/2); d < bestDiff {
			k, bestDiff = j+1, d
		}
	}
	nA := 0
	for _, t := range targets[:k] {
		nA += t
	}
	// principal axis of the pixels
	var mx, my float64
	for _, p := range pix {
		mx += float64(int(p) % f.W)
		my += float64(int(p) / f.W)
	}
	mx /= float64(len(pix))
	my /= float64(len(pix))
	var sxx, syy, sxy float64
	for _, p := range pix {
		dx, dy := float64(int(p)%f.W)-mx, float64(int(p)/f.W)-my
		sxx += dx * dx
		syy += dy * dy
		sxy += dx * dy
	}
	theta := 0.5 * math.Atan2(2*sxy, sxx-syy)
	h := HashUint64(f.WorldSeed, "fit-cut", f.Opts.Name, salt, fmt.Sprint(depth))
	theta += (float64(h>>11)/(1<<53) - 0.5) * 0.6 // up to +-17 degrees of jitter
	ax, ay := math.Cos(theta), math.Sin(theta)
	extent := math.Sqrt(float64(len(pix)))
	amp := fitCutAmp * extent
	wave := fitCutWave * extent
	type kv struct {
		k float64
		p int32
	}
	keys := make([]kv, len(pix))
	for i, p := range pix {
		x, y := float64(int(p)%f.W), float64(int(p)/f.W)
		keys[i] = kv{x*ax + y*ay + amp*noise2(h, x/wave, y/wave), p}
	}
	sort.Slice(keys, func(a, b int) bool {
		if keys[a].k != keys[b].k {
			return keys[a].k < keys[b].k
		}
		return keys[a].p < keys[b].p
	})
	a := make([]int32, nA)
	b := make([]int32, len(pix)-nA)
	for i := range keys {
		if i < nA {
			a[i] = keys[i].p
		} else {
			b[i-nA] = keys[i].p
		}
	}
	if err := f.bisect(salt, children[:k], targets[:k], a, depth*2+1); err != nil {
		return err
	}
	return f.bisect(salt, children[k:], targets[k:], b, depth*2+2)
}

// summarise computes area and a representative point for every node.
func (f *Fit) summarise() {
	pa := f.PixelKm * f.PixelKm
	for i := range f.Nodes {
		n := &f.Nodes[i]
		cnt := n.End - n.Start
		n.AreaKm2 = math.Round(float64(cnt)*pa*100) / 100
		var mx, my float64
		for _, p := range f.Order[n.Start:n.End] {
			mx += float64(int(p) % f.W)
			my += float64(int(p) / f.W)
		}
		mx /= float64(cnt)
		my /= float64(cnt)
		best, bd := f.Order[n.Start], math.Inf(1)
		for _, p := range f.Order[n.Start:n.End] {
			dx, dy := float64(int(p)%f.W)-mx, float64(int(p)/f.W)-my
			if d := dx*dx + dy*dy; d < bd {
				best, bd = p, d
			}
		}
		lon, lat := f.PixelLonLat(best)
		n.Centre = [2]float64{round(lon, 1e6), round(lat, 1e6)}
	}
}

// PixelLonLat returns the centre of pixel p.
func (f *Fit) PixelLonLat(p int32) (lon, lat float64) {
	x := f.X0 + (float64(int(p)%f.W)+0.5)*f.PixelKm
	y := f.Y0 + (float64(int(p)/f.W)+0.5)*f.PixelKm
	return f.Proj.Inverse(x, y)
}

// name gives every node an id, a code, a language and a name.
func (f *Fit) name(w *World) {
	sim := w.LangSim
	// communities near the region
	var comms []int
	var cx, cy []float64
	for ci, c := range sim.Communities {
		lon, lat := w.Planet.Grid.Cells[c.Cell].Lon, w.Planet.Grid.Cells[c.Cell].Lat
		x, y := f.Proj.Forward(lon, lat)
		if x >= f.X0-2000 && x <= f.X0+float64(f.W)*f.PixelKm+2000 && y >= f.Y0-2000 && y <= f.Y0+float64(f.H)*f.PixelKm+2000 {
			comms = append(comms, ci)
			cx = append(cx, x)
			cy = append(cy, y)
		}
	}
	if len(comms) == 0 { // nothing nearby: take the closest to the centre
		best, bd := 0, math.Inf(1)
		cv := LatLonToVec(f.Proj.CentreLat, f.Proj.CentreLon)
		for ci, c := range sim.Communities {
			if d := AngleKm(cv, w.Planet.Grid.Cells[c.Cell].Pos); d < bd {
				best, bd = ci, d
			}
		}
		x, y := f.Proj.Forward(w.Planet.Grid.Cells[sim.Communities[best].Cell].Lon, w.Planet.Grid.Cells[sim.Communities[best].Cell].Lat)
		comms, cx, cy = []int{best}, []float64{x}, []float64{y}
	}
	langs := map[string]bool{}
	usedID := map[string]bool{}
	usedName := map[string]bool{} // level|parent|name, and level|name above the two finest levels
	order := f.dfs()              // input row order must not matter
	for _, i := range order {
		n := &f.Nodes[i]
		x, y := f.Proj.Forward(n.Centre[0], n.Centre[1])
		best, bd := 0, math.Inf(1)
		for j := range comms {
			if d := (cx[j]-x)*(cx[j]-x) + (cy[j]-y)*(cy[j]-y); d < bd {
				best, bd = j, d
			}
		}
		n.comm = comms[best]
		n.Language = sim.Languages[sim.Communities[n.comm].Language].ID
		langs[n.Language] = true
		// id and code from the key
		for a := 0; ; a++ {
			h := HashUint64(f.WorldSeed, "fit-id", f.Opts.Name, n.Key, fmt.Sprint(a))
			id := fmt.Sprintf("e2:%s:%s", f.levelTag(n.Depth), base36(h, 7))
			if !usedID[id] {
				usedID[id] = true
				n.ID = id
				n.Code = strings.ToUpper(strings.ReplaceAll(strings.TrimPrefix(id, "e2:"), ":", "_"))
				n.Code = "E2_" + n.Code
				break
			}
		}
	}
	unique := len(f.Levels) - 2 // levels above this one need globally unique names
	for _, i := range order {
		n := &f.Nodes[i]
		if n.parent >= 0 {
			n.ParentID = f.Nodes[n.parent].ID
		}
		words := sim.Communities[n.comm].Words
		vowels := languageVowels(words)
		for a := 0; ; a++ {
			nm := Pronounceable(fitName(words, HashUint64(f.WorldSeed, "fit-name", f.Opts.Name, n.Key, fmt.Sprint(a)), a), vowels)
			k1 := n.Level + "|" + n.Parent + "|" + nm
			k2 := n.Level + "||" + nm
			if usedName[k1] || (n.Depth < unique && usedName[k2]) {
				continue
			}
			usedName[k1], usedName[k2] = true, true
			n.Name = nm
			break
		}
	}
	for l := range langs {
		f.Languages = append(f.Languages, l)
	}
	sort.Strings(f.Languages)
}

func (f *Fit) levelTag(depth int) string {
	return fmt.Sprintf("%s%d", strings.ToLower(f.Opts.Name), depth)
}

// fitName builds a place name from a community's modern words: one, two or
// three roots. Later attempts lean towards longer names, so collisions die
// out.
func fitName(words []string, h uint64, attempt int) string {
	r := NewRNG(fmt.Sprint(h), "name")
	parts := 1 + r.Intn(2)
	if attempt > 3 {
		parts = 2 + r.Intn(2)
	}
	if attempt > 12 {
		parts = 3
	}
	var b strings.Builder
	for k := 0; k < parts; k++ {
		wd := []rune(words[r.Intn(len(words))])
		if k > 0 && len(wd) > 3 && r.Float64() < 0.5 {
			wd = wd[:2+r.Intn(len(wd)-2)]
		}
		b.WriteString(string(wd))
	}
	nm := []rune(b.String())
	if len(nm) > 14 {
		nm = nm[:14]
	}
	if attempt > 30 {
		nm = append(nm, []rune(base36(h, 2))...)
	}
	return capitalise(string(nm))
}

// ---------------------------------------------------------------------------
// Picks: deterministic choices keyed by an opaque token. A transform maps a
// real record to a token (for example an HMAC of its id with a secret key)
// and uses these to get the same fake value every time. They are simple on
// purpose, so other languages can reproduce them; see FIT.md.

// TokenHash is the first 8 bytes, big-endian, of SHA-256(purpose 0x00 token).
func TokenHash(purpose, token string) uint64 {
	s := sha256.Sum256([]byte(purpose + "\x00" + token))
	return binary.BigEndian.Uint64(s[:8])
}

// PickWeighted picks an index with probability proportional to weight.
func PickWeighted(weights []int, h uint64) int {
	total := uint64(0)
	for _, w := range weights {
		total += uint64(w)
	}
	if total == 0 {
		return 0
	}
	r := h % total
	for i, w := range weights {
		if r < uint64(w) {
			return i
		}
		r -= uint64(w)
	}
	return len(weights) - 1
}

// PickPoint returns a point inside node i for the token: a pixel chosen by
// the token, then a position inside it.
func (f *Fit) PickPoint(i int, token string) (lon, lat float64) {
	n := f.Nodes[i]
	return PickPointIn(f.PixelLonLatTable(), n.Start, n.End, f.PixelKm, token)
}

// PickPointIn is PickPoint over a pixel-centre table (lon, lat pairs), as
// shipped in pixels.bin.
func PickPointIn(centres []float32, start, end int, pixelKm float64, token string) (lon, lat float64) {
	h := TokenHash("point", token)
	p := start + int(h%uint64(end-start))
	lon, lat = float64(centres[2*p]), float64(centres[2*p+1])
	j := TokenHash("point-jitter", token)
	fx := float64(j>>32)/4294967296.0 - 0.5
	fy := float64(j&0xffffffff)/4294967296.0 - 0.5
	dlat := pixelKm / 111.195
	lat += fy * dlat
	lon += fx * dlat / math.Cos(lat*math.Pi/180)
	return round(lon, 1e6), round(lat, 1e6)
}

// PixelLonLatTable returns float32 lon, lat of every pixel in Order.
func (f *Fit) PixelLonLatTable() []float32 {
	out := make([]float32, 2*len(f.Order))
	for k, p := range f.Order {
		lon, lat := f.PixelLonLat(p)
		out[2*k], out[2*k+1] = float32(lon), float32(lat)
	}
	return out
}

// PickDigits returns n decimal digits for the token and purpose.
func PickDigits(purpose, token string, n int) string {
	var b strings.Builder
	for blk := 0; b.Len() < n; blk++ {
		h := TokenHash(fmt.Sprintf("%s#%d", purpose, blk), token)
		s := fmt.Sprintf("%019d", h%10000000000000000000)
		b.WriteString(s)
	}
	return b.String()[:n]
}

// FillPattern replaces every X in pattern with a digit from the token.
func FillPattern(purpose, token, pattern string) string {
	n := strings.Count(pattern, "X")
	d := PickDigits(purpose, token, n)
	var b strings.Builder
	k := 0
	for _, r := range pattern {
		if r == 'X' {
			b.WriteByte(d[k])
			k++
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// cleanFragments hands stray pieces of a node (everything but its largest
// 4-connected piece) to the neighbouring leaf that surrounds them most, from
// the finest level up. A piece is only moved if every leaf in it keeps
// pixels elsewhere, so no boundary ever becomes empty. Then the pixel order is
// rebuilt so each node is a contiguous range again.
func (f *Fit) cleanFragments() {
	for d := len(f.Levels) - 1; d >= 1; d-- {
		for pass := 0; pass < 3; pass++ {
			if f.cleanLevel(d) == 0 {
				break
			}
		}
	}
	f.rebuildOrder()
}

func (f *Fit) ancestorsAt(d int) []int32 {
	anc := make([]int32, len(f.Nodes))
	for i := range f.Nodes {
		a := i
		for a >= 0 && f.Nodes[a].Depth > d {
			a = f.Nodes[a].parent
		}
		if a >= 0 && f.Nodes[a].Depth == d {
			anc[i] = int32(a)
		} else {
			anc[i] = -1
		}
	}
	return anc
}

func (f *Fit) cleanLevel(d int) int {
	anc := f.ancestorsAt(d)
	lab := func(p int) int32 {
		l := f.Label[p]
		if l < 0 {
			return -1
		}
		return anc[l]
	}
	leafPixels := map[int32]int{}
	for _, l := range f.Label {
		if l >= 0 {
			leafPixels[l]++
		}
	}
	type comp struct {
		node int32
		pix  []int
	}
	seen := make([]bool, len(f.Label))
	var comps []comp
	for p := range f.Label {
		l := lab(p)
		if l < 0 || seen[p] {
			continue
		}
		c := comp{node: l}
		stack := []int{p}
		seen[p] = true
		for len(stack) > 0 {
			q := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			c.pix = append(c.pix, q)
			x, y := q%f.W, q/f.W
			for _, o := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				xx, yy := x+o[0], y+o[1]
				if xx < 0 || yy < 0 || xx >= f.W || yy >= f.H {
					continue
				}
				r := yy*f.W + xx
				if !seen[r] && lab(r) == l {
					seen[r] = true
					stack = append(stack, r)
				}
			}
		}
		comps = append(comps, c)
	}
	largest := map[int32]int{}
	for k, c := range comps {
		if j, ok := largest[c.node]; !ok || len(c.pix) > len(comps[j].pix) {
			largest[c.node] = k
		}
	}
	moved := 0
	for k, c := range comps {
		if largest[c.node] == k {
			continue
		}
		// leaves in this piece must survive elsewhere
		inPiece := map[int32]int{}
		for _, p := range c.pix {
			inPiece[f.Label[p]]++
		}
		ok := true
		for l, n := range inPiece {
			if leafPixels[l] <= n {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		// most common neighbouring leaf outside the piece
		votes := map[int32]int{}
		for _, q := range c.pix {
			x, y := q%f.W, q/f.W
			for _, o := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				xx, yy := x+o[0], y+o[1]
				if xx < 0 || yy < 0 || xx >= f.W || yy >= f.H {
					continue
				}
				r := yy*f.W + xx
				if l2 := f.Label[r]; l2 >= 0 && lab(r) != c.node {
					votes[l2]++
				}
			}
		}
		best, bv := int32(-1), 0
		for l, v := range votes {
			if v > bv || (v == bv && f.Nodes[l].Key < f.Nodes[best].Key) {
				best, bv = l, v
			}
		}
		if best < 0 {
			continue // an island: nothing to merge with
		}
		for _, p := range c.pix {
			leafPixels[f.Label[p]]--
			f.Label[p] = best
			leafPixels[best]++
		}
		moved++
	}
	return moved
}

// rebuildOrder regroups the pixels so every node is a contiguous range.
func (f *Fit) rebuildOrder() {
	byLeaf := map[int32][]int32{}
	for p, l := range f.Label {
		if l >= 0 {
			byLeaf[l] = append(byLeaf[l], int32(p))
		}
	}
	f.Order = f.Order[:0]
	var walk func(i int)
	walk = func(i int) {
		n := &f.Nodes[i]
		n.Start = len(f.Order)
		if n.Leaf {
			f.Order = append(f.Order, byLeaf[int32(i)]...) // already ascending
		}
		for _, c := range n.children {
			walk(c)
		}
		n.End = len(f.Order)
	}
	walk(f.root())
}

// Cut-line wiggle, as fractions of a node's size: how far a border strays
// from a straight line, and over what length it wavers.
var fitCutAmp, fitCutWave = 0.18, 0.35

// languageVowels returns a language's vowels, repeated by how often they
// occur in its words, for picking epenthetic vowels that sound like it.
func languageVowels(words []string) []rune {
	count := map[rune]int{}
	for _, w := range words {
		for _, r := range strings.ToLower(w) {
			if strings.ContainsRune("aeiou", r) {
				count[r]++
			}
		}
	}
	var out []rune
	for _, v := range "aeiou" {
		n := count[v] * 12 / (1 + totalCount(count))
		if count[v] > 0 && n == 0 {
			n = 1
		}
		for k := 0; k < n; k++ {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		out = []rune("aeio")
	}
	return out
}

func totalCount(m map[rune]int) int {
	t := 0
	for _, v := range m {
		t += v
	}
	return t
}

// Pronounceable breaks up consonant clusters: no run of more than two
// consonants, and a word may only start with two if the second is r, l, w, y
// or h. Vowels come from the language's own inventory, chosen by hash, so a
// word always repairs the same way. Words separated by spaces are repaired
// one by one; capitalisation is kept.
func Pronounceable(word string, vowels []rune) string {
	isV := func(r rune) bool { return strings.ContainsRune("aeiouyAEIOUY", r) }
	parts := strings.Split(word, " ")
	for pi, part := range parts {
		rs := []rune(part)
		if len(rs) == 0 {
			continue
		}
		h := HashUint64("pron", part)
		pick := func(k int) rune {
			return vowels[int((h>>uint(k%50))%uint64(len(vowels)))]
		}
		var out []rune
		run := 0
		for i, r := range rs {
			if isV(r) {
				run = 0
				out = append(out, r)
				continue
			}
			insert := run >= 2
			if i == 1 && run == 1 && !strings.ContainsRune("rlwyhRLWYH", r) {
				insert = true
			}
			if insert {
				out = append(out, pick(i))
				run = 0
			}
			out = append(out, r)
			run++
		}
		hasV := false
		for _, r := range out {
			if isV(r) {
				hasV = true
			}
		}
		if !hasV {
			out = append(out, pick(len(out)))
		}
		if len(out) > 0 && rs[0] >= 'A' && rs[0] <= 'Z' && out[0] >= 'a' && out[0] <= 'z' {
			out[0] -= 32
		}
		parts[pi] = string(out)
	}
	return strings.Join(parts, " ")
}

// pronounceableNames repairs a name table and merges names that become equal.
func pronounceableNames(names []NameFreq, vowels []rune) []NameFreq {
	idx := map[string]int{}
	var out []NameFreq
	for _, n := range names {
		p := Pronounceable(n.Name, vowels)
		if i, ok := idx[p]; ok {
			out[i].Freq += n.Freq
			continue
		}
		idx[p] = len(out)
		out = append(out, NameFreq{Name: p, Freq: n.Freq})
	}
	return out
}
