package core

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FitMeta is fit.json: what was fitted, where, and how to read the pixels.
type FitMeta struct {
	Name          string            `json:"name"`
	WorldSeed     string            `json:"world_seed"`
	WorldVersion  string            `json:"world_version"`
	Country       string            `json:"carved_from_country"`
	Levels        []string          `json:"levels"`
	Counts        map[string]int    `json:"counts"`
	AreaKm2       float64           `json:"area_km2"`
	PixelKm       float64           `json:"pixel_km"`
	Pixels        int               `json:"pixels"`
	Projection    map[string]any    `json:"projection"`
	Languages     []string          `json:"languages"`
	TenantID      string            `json:"tenant_id"`
	HierarchyType string            `json:"hierarchy_type"`
	Locale        string            `json:"locale"`
	Files         map[string]string `json:"files"`
}

// WriteFitPack writes the fit to dir.
func WriteFitPack(dir string, f *Fit, w *World) error {
	for _, sub := range []string{"geometry", "digit", "names"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return err
		}
	}
	counts := map[string]int{}
	for _, n := range f.Nodes {
		counts[n.Level]++
	}
	root := f.root()
	meta := FitMeta{
		Name: f.Opts.Name, WorldSeed: f.WorldSeed, WorldVersion: "1.0.0", Country: f.Country,
		Levels: f.Levels, Counts: counts, AreaKm2: f.Nodes[root].AreaKm2, PixelKm: f.PixelKm,
		Pixels: len(f.Order),
		Projection: map[string]any{"type": "azimuthal_equidistant", "centre": []float64{f.Proj.CentreLon, f.Proj.CentreLat},
			"width": f.W, "height": f.H, "x0_km": f.X0, "y0_km": f.Y0},
		Languages: f.Languages, TenantID: f.Opts.TenantID, HierarchyType: f.Opts.HierarchyType, Locale: f.Opts.Locale,
		Files: map[string]string{
			"nodes.jsonl":               "one fitted boundary per line; join on key",
			"pixels.bin":                "float32 little-endian lon,lat pixel centres; node pixels = [start,end)",
			"geometry/<level>.geojson":  "polygons per level",
			"digit/hierarchy.json":      "boundary-service boundary-hierarchy-definition/_create body",
			"digit/boundaries.jsonl":    "boundary-service boundary/_create items",
			"digit/relationships.jsonl": "boundary-service boundary-relationships/_create items, parents first",
			"digit/localization.jsonl":  "localization messages for boundary names",
			"names/<language>.jsonl":    "given names and surnames with frequencies",
			"testvectors.json":          "expected outputs of the pick functions",
		},
	}
	if err := writeJSONFile(filepath.Join(dir, "fit.json"), meta); err != nil {
		return err
	}

	// nodes, parents before children
	order := f.dfs()
	if err := writeLines(filepath.Join(dir, "nodes.jsonl"), len(order), func(k int) any { return f.Nodes[order[k]] }); err != nil {
		return err
	}

	// pixels
	tab := f.PixelLonLatTable()
	pf, err := os.Create(filepath.Join(dir, "pixels.bin"))
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(pf, 1<<20)
	if err := binary.Write(bw, binary.LittleEndian, tab); err != nil {
		return err
	}
	bw.Flush()
	pf.Close()

	// geometry per level
	for d, level := range f.Levels {
		fc := f.LevelGeoJSON(d)
		if err := writeJSONFile(filepath.Join(dir, "geometry", safeFile(level)+".geojson"), fc); err != nil {
			return err
		}
	}

	// DIGIT boundary files
	var hier []map[string]any
	for d, l := range f.Levels {
		var parent any
		if d > 0 {
			parent = f.Levels[d-1]
		}
		hier = append(hier, map[string]any{"boundaryType": l, "parentBoundaryType": parent, "active": true})
	}
	if err := writeJSONFile(filepath.Join(dir, "digit", "hierarchy.json"), map[string]any{
		"BoundaryHierarchy": map[string]any{"tenantId": f.Opts.TenantID, "hierarchyType": f.Opts.HierarchyType, "boundaryHierarchy": hier},
	}); err != nil {
		return err
	}
	if err := writeLines(filepath.Join(dir, "digit", "boundaries.jsonl"), len(order), func(k int) any {
		n := f.Nodes[order[k]]
		return map[string]any{"tenantId": f.Opts.TenantID, "code": n.Code,
			"geometry":          map[string]any{"type": "Point", "coordinates": n.Centre},
			"additionalDetails": map[string]any{"name": n.Name}}
	}); err != nil {
		return err
	}
	if err := writeLines(filepath.Join(dir, "digit", "relationships.jsonl"), len(order), func(k int) any {
		n := f.Nodes[order[k]]
		var parent any
		if n.parent >= 0 {
			parent = f.Nodes[n.parent].Code
		}
		return map[string]any{"tenantId": f.Opts.TenantID, "code": n.Code, "hierarchyType": f.Opts.HierarchyType,
			"boundaryType": n.Level, "parent": parent}
	}); err != nil {
		return err
	}
	module := "hcm-boundary-" + strings.ToLower(digitLocaleKey(f.Opts.HierarchyType))
	if err := writeLines(filepath.Join(dir, "digit", "localization.jsonl"), len(order), func(k int) any {
		n := f.Nodes[order[k]]
		return map[string]any{"code": n.Code, "message": n.Name, "module": module, "locale": f.Opts.Locale}
	}); err != nil {
		return err
	}

	// person names for the languages in use
	names := map[string][2][]NameFreq{}
	for _, l := range f.Languages {
		li := indexOfLanguage(w.LangSim, l)
		given, surnames := LanguageNames(w.LangSim, li)
		vowels := languageVowels(langWords(w.LangSim, li))
		given, surnames = pronounceableNames(given, vowels), pronounceableNames(surnames, vowels)
		names[l] = [2][]NameFreq{given, surnames}
		var rows []map[string]any
		for _, g := range given {
			rows = append(rows, map[string]any{"type": "given", "name": g.Name, "freq": g.Freq})
		}
		for _, s := range surnames {
			rows = append(rows, map[string]any{"type": "surname", "name": s.Name, "freq": s.Freq})
		}
		if err := writeLines(filepath.Join(dir, "names", safeName(l)+".jsonl"), len(rows), func(k int) any { return rows[k] }); err != nil {
			return err
		}
	}

	// test vectors for ports of the pick functions
	leaf := -1
	for _, i := range order {
		if f.Nodes[i].Leaf {
			leaf = i
			break
		}
	}
	lang := f.Nodes[leaf].Language
	var vec []map[string]any
	for _, tok := range []string{"a", "token-1", "0f3c9a7e5b21d4c8", "ünïcødé"} {
		lon, lat := PickPointIn(tab, f.Nodes[leaf].Start, f.Nodes[leaf].End, f.PixelKm, tok)
		g, s := PickPersonName(names[lang][0], names[lang][1], tok)
		vec = append(vec, map[string]any{
			"token":            tok,
			"token_hash_point": fmt.Sprintf("%016x", TokenHash("point", tok)),
			"point_node_key":   f.Nodes[leaf].Key,
			"point":            []float64{lon, lat},
			"name_language":    lang,
			"given":            g,
			"surname":          s,
			"digits_10":        PickDigits("phone", tok, 10),
			"pattern":          "+234 9XX XXX XXXX",
			"pattern_filled":   FillPattern("phone", tok, "+234 9XX XXX XXXX"),
		})
	}
	return writeJSONFile(filepath.Join(dir, "testvectors.json"), vec)
}

// PickPersonName picks a given name and a surname for the token.
func PickPersonName(given, surnames []NameFreq, token string) (string, string) {
	gw := make([]int, len(given))
	for i, g := range given {
		gw[i] = g.Freq
	}
	sw := make([]int, len(surnames))
	for i, s := range surnames {
		sw[i] = s.Freq
	}
	return given[PickWeighted(gw, TokenHash("given", token))].Name, surnames[PickWeighted(sw, TokenHash("surname", token))].Name
}

// digitLocaleKey mirrors HCM's getTransformedLocale.
func digitLocaleKey(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	return strings.Map(func(r rune) rune {
		switch r {
		case '.', ':', '-', ' ', '\t', '/':
			return '_'
		}
		return r
	}, s)
}

func safeFile(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, s)
}

func (f *Fit) dfs() []int {
	var out []int
	var walk func(i int)
	walk = func(i int) {
		out = append(out, i)
		for _, c := range f.Nodes[i].children {
			walk(c)
		}
	}
	walk(f.root())
	return out
}

func writeJSONFile(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func writeLines(path string, n int, row func(k int) any) error {
	fh, err := os.Create(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	bw := bufio.NewWriterSize(fh, 1<<20)
	enc := json.NewEncoder(bw)
	for k := 0; k < n; k++ {
		if err := enc.Encode(row(k)); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// ---------------------------------------------------------------------------
// Polygons from the pixel grid.

type fitEdge struct {
	lab  int32
	s, e int64
}

// LevelGeoJSON traces the polygons of every node at depth d.
func (f *Fit) LevelGeoJSON(d int) *FeatureCollection {
	// ancestor at depth d of each leaf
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
	lab := func(x, y int) int32 {
		if x < 0 || y < 0 || x >= f.W || y >= f.H {
			return -1
		}
		l := f.Label[y*f.W+x]
		if l < 0 {
			return -1
		}
		return anc[l]
	}
	W1 := int64(f.W + 1)
	v := func(x, y int) int64 { return int64(y)*W1 + int64(x) }
	var edges []fitEdge
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			l := lab(x, y)
			if l < 0 {
				continue
			}
			// region kept on the right of each edge
			if lab(x, y-1) != l {
				edges = append(edges, fitEdge{l, v(x+1, y), v(x, y)})
			}
			if lab(x+1, y) != l {
				edges = append(edges, fitEdge{l, v(x+1, y+1), v(x+1, y)})
			}
			if lab(x, y+1) != l {
				edges = append(edges, fitEdge{l, v(x, y+1), v(x+1, y+1)})
			}
			if lab(x-1, y) != l {
				edges = append(edges, fitEdge{l, v(x, y), v(x, y+1)})
			}
		}
	}
	sort.Slice(edges, func(a, b int) bool {
		if edges[a].lab != edges[b].lab {
			return edges[a].lab < edges[b].lab
		}
		if edges[a].s != edges[b].s {
			return edges[a].s < edges[b].s
		}
		return edges[a].e < edges[b].e
	})
	used := make([]bool, len(edges))
	toLL := func(vx int64) []float64 {
		x := f.X0 + float64(vx%W1)*f.PixelKm
		y := f.Y0 + float64(vx/W1)*f.PixelKm
		lon, lat := f.Proj.Inverse(x, y)
		return []float64{round(lon, 1e6), round(lat, 1e6)}
	}
	dir := func(a, b int64) (int64, int64) { return b%W1 - a%W1, b/W1 - a/W1 }
	fc := &FeatureCollection{Type: "FeatureCollection"}
	for lo := 0; lo < len(edges); {
		hi := lo
		for hi < len(edges) && edges[hi].lab == edges[lo].lab {
			hi++
		}
		seg := edges[lo:hi]
		find := func(s int64) []int {
			k := sort.Search(len(seg), func(i int) bool { return seg[i].s >= s })
			var out []int
			for ; k < len(seg) && seg[k].s == s; k++ {
				if !used[lo+k] {
					out = append(out, k)
				}
			}
			return out
		}
		var rings [][][]float64
		for k := range seg {
			if used[lo+k] {
				continue
			}
			used[lo+k] = true
			start := seg[k].s
			var verts []int64
			verts = append(verts, seg[k].s)
			prev, cur := seg[k].s, seg[k].e
			for cur != start {
				verts = append(verts, cur)
				opts := find(cur)
				if len(opts) == 0 {
					break
				}
				pick := opts[0]
				if len(opts) > 1 { // pinch: take the right turn, keeping pieces apart
					dx, dy := dir(prev, cur)
					best := math.MaxInt
					for _, o := range opts {
						ex, ey := dir(cur, seg[o].e)
						cross := dx*ey - dy*ex
						rank := 1
						if cross < 0 {
							rank = 0
						} else if cross > 0 {
							rank = 2
						}
						if rank < best {
							best, pick = rank, o
						}
					}
				}
				used[lo+pick] = true
				prev, cur = cur, seg[pick].e
			}
			// drop collinear vertices
			n := len(verts)
			var ring [][]float64
			for i := 0; i < n; i++ {
				a, b, c := verts[(i+n-1)%n], verts[i], verts[(i+1)%n]
				ax, ay := dir(a, b)
				bx, by := dir(b, c)
				if ax*by-ay*bx == 0 {
					continue
				}
				ring = append(ring, toLL(b))
			}
			if len(ring) < 3 {
				continue
			}
			ring = append(ring, ring[0])
			rings = append(rings, ring)
		}
		node := f.Nodes[seg[0].lab]
		polys := assemblePolygons(rings)
		var geom map[string]any
		if len(polys) == 1 {
			geom = map[string]any{"type": "Polygon", "coordinates": polys[0]}
		} else {
			geom = map[string]any{"type": "MultiPolygon", "coordinates": polys}
		}
		fc.Features = append(fc.Features, Feature{Type: "Feature", Geometry: geom, Properties: map[string]any{
			"id": node.ID, "code": node.Code, "name": node.Name, "level": node.Level,
			"parent_id": node.ParentID, "language": node.Language, "area_km2": node.AreaKm2,
		}})
		lo = hi
	}
	return fc
}

// ReadFitInput reads a tree as JSON lines.
func ReadFitInput(path string) ([]FitInputNode, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	var out []FitInputNode
	ln := 0
	for sc.Scan() {
		ln++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var n FitInputNode
		if err := json.Unmarshal([]byte(line), &n); err != nil {
			return nil, fmt.Errorf("line %d: %v", ln, err)
		}
		out = append(out, n)
	}
	return out, sc.Err()
}

// SampleTree makes an anonymous tree with roughly Nigeria's boundary shape
// (1 country, 37 states, 774 LGAs, ~8,800 wards, ~90,000 settlements) for
// testing at full scale. Branching varies like a real hierarchy.
func SampleTree(seed string, scale float64) []FitInputNode {
	r := NewRNG(seed, "sample-tree")
	levels := []string{"Country", "State", "LGA", "Ward", "Settlement"}
	var out []FitInputNode
	key := func(d, i int) string { return fmt.Sprintf("k%d-%07d", d, i) }
	counter := make([]int, len(levels))
	add := func(d int, parent string) string {
		k := key(d, counter[d])
		counter[d]++
		out = append(out, FitInputNode{Key: k, Parent: parent, Level: levels[d]})
		return k
	}
	vary := func(mean float64, spread float64) int {
		v := mean * math.Exp(r.Norm()*spread)
		if v < 1 {
			v = 1
		}
		return int(math.Round(v))
	}
	root := add(0, "")
	states := int(math.Max(1, math.Round(37*math.Min(1, scale*4))))
	for s := 0; s < states; s++ {
		sk := add(1, root)
		lgas := vary(20.9*math.Min(1, scale*2), 0.35)
		for l := 0; l < lgas; l++ {
			lk := add(2, sk)
			wards := vary(11.4*math.Exp(-0.031), 0.25)
			for wi := 0; wi < wards; wi++ {
				wk := add(3, lk)
				settles := vary(10.2*math.Exp(-0.32), 0.8) // lognormal mean correction
				for k := 0; k < settles; k++ {
					add(4, wk)
				}
			}
		}
	}
	return out
}

// PreviewPNG draws the fit: colour by the node at depth colourDepth, dark
// lines on every boundary, thicker for higher levels. Scale is pixels per
// fit pixel.
func (f *Fit) PreviewPNG(path string, colourDepth, scale int) error {
	if scale < 1 {
		scale = 1
	}
	ancAt := func(leaf int32, d int) int32 {
		a := int(leaf)
		for a >= 0 && f.Nodes[a].Depth > d {
			a = f.Nodes[a].parent
		}
		return int32(a)
	}
	img := image.NewRGBA(image.Rect(0, 0, f.W*scale, f.H*scale))
	sea := color.RGBA{14, 42, 92, 255}
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			l := f.Label[y*f.W+x]
			c := sea
			if l >= 0 {
				a := ancAt(l, colourDepth)
				h := HashUint64("colour", f.Nodes[a].Key)
				c = color.RGBA{uint8(110 + h%120), uint8(110 + (h>>8)%120), uint8(90 + (h>>16)%110), 255}
				// darken by boundary level
				for d := 1; d < len(f.Levels); d++ {
					edge := false
					for _, o := range [][2]int{{1, 0}, {0, 1}} {
						xx, yy := x+o[0], y+o[1]
						if xx < f.W && yy < f.H {
							l2 := f.Label[yy*f.W+xx]
							if l2 >= 0 && ancAt(l2, d) != ancAt(l, d) {
								edge = true
							}
						}
					}
					if edge {
						k := uint8(255 - 60*(len(f.Levels)-d))
						c = color.RGBA{uint8(int(c.R) * int(k) / 255 / 2), uint8(int(c.G) * int(k) / 255 / 2), uint8(int(c.B) * int(k) / 255 / 2), 255}
						break
					}
				}
			}
			for sy := 0; sy < scale; sy++ {
				for sx := 0; sx < scale; sx++ {
					img.Set(x*scale+sx, (f.H-1-y)*scale+sy, c)
				}
			}
		}
	}
	fh, err := os.Create(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	return png.Encode(fh, img)
}

// Fragments reports, per level, how many nodes are split into more than one
// 4-connected piece and what share of the level's pixels sit outside each
// node's largest piece.
func (f *Fit) Fragments() map[string][2]float64 {
	out := map[string][2]float64{}
	for d, level := range f.Levels {
		anc := make([]int32, len(f.Nodes))
		for i := range f.Nodes {
			a := i
			for a >= 0 && f.Nodes[a].Depth > d {
				a = f.Nodes[a].parent
			}
			anc[i] = int32(a)
		}
		lab := func(p int) int32 {
			l := f.Label[p]
			if l < 0 {
				return -1
			}
			return anc[l]
		}
		seen := make([]bool, len(f.Label))
		largest := map[int32]int{}
		pieces := map[int32]int{}
		total := 0
		stack := []int{}
		for p := range f.Label {
			l := lab(p)
			if l < 0 || seen[p] {
				continue
			}
			size := 0
			stack = append(stack[:0], p)
			seen[p] = true
			for len(stack) > 0 {
				q := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				size++
				x, y := q%f.W, q/f.W
				for _, o := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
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
			pieces[l]++
			total += size
			if size > largest[l] {
				largest[l] = size
			}
		}
		split, inLargest := 0, 0
		for l, n := range pieces {
			if n > 1 {
				split++
			}
			inLargest += largest[l]
		}
		out[level] = [2]float64{float64(split) / float64(len(pieces)), 1 - float64(inLargest)/float64(total)}
	}
	return out
}
