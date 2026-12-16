package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

var (
	smallWorldOnce sync.Once
	smallWorld     *World
)

// fitTestWorld is a small world, built once per test run.
func fitTestWorld(t *testing.T) *World {
	t.Helper()
	smallWorldOnce.Do(func() {
		s := DefaultSettings()
		s.Seed = "fit-test"
		s.CellsFreq = 60
		s.Settlements = 400
		p, err := GeneratePlanet(s)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]string, len(p.Settlements))
		for i := range ids {
			ids[i] = "e2:pl:" + Base36ID(s.Seed, "place", i)
		}
		smallWorld = BuildWorld(p, SimulateLanguages(p, ids), ids)
	})
	return smallWorld
}

func fitSmall(t *testing.T) (*Fit, []FitInputNode) {
	t.Helper()
	in := SampleTree("t", 0.03)
	f, err := RunFit(fitTestWorld(t), in, FitOptions{Name: "ng", AreaKm2: 40000, TenantID: "ng", HierarchyType: "ADMIN"})
	if err != nil {
		t.Fatal(err)
	}
	return f, in
}

func TestFitTreeErrors(t *testing.T) {
	w := fitTestWorld(t)
	cases := map[string][]FitInputNode{
		"duplicate key": {{Key: "a", Level: "C"}, {Key: "a", Parent: "a", Level: "S"}},
		"two roots":     {{Key: "a", Level: "C"}, {Key: "b", Level: "C"}},
		"no root":       {{Key: "a", Parent: "b", Level: "C"}, {Key: "b", Parent: "a", Level: "C"}},
		"missing":       {{Key: "a", Level: "C"}, {Key: "b", Parent: "x", Level: "S"}},
		"mixed levels":  {{Key: "a", Level: "C"}, {Key: "b", Parent: "a", Level: "S"}, {Key: "c", Parent: "a", Level: "T"}},
		"level reused":  {{Key: "a", Level: "C"}, {Key: "b", Parent: "a", Level: "C"}},
		"empty level":   {{Key: "a"}},
	}
	for name, in := range cases {
		if _, err := RunFit(w, in, FitOptions{AreaKm2: 5000}); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestFitStructure(t *testing.T) {
	f, in := fitSmall(t)
	if len(f.Nodes) != len(in) {
		t.Fatalf("nodes %d, input %d", len(f.Nodes), len(in))
	}
	ids, codes := map[string]bool{}, map[string]bool{}
	sibling := map[string]bool{}
	for i, n := range f.Nodes {
		if n.End <= n.Start {
			t.Fatalf("%s has no land", n.Key)
		}
		if ids[n.ID] || codes[n.Code] {
			t.Fatalf("duplicate id or code %s %s", n.ID, n.Code)
		}
		ids[n.ID], codes[n.Code] = true, true
		k := n.Parent + "|" + n.Name
		if sibling[k] {
			t.Fatalf("two siblings named %s", n.Name)
		}
		sibling[k] = true
		if n.Name == "" || n.Language == "" {
			t.Fatalf("%s: missing name or language", n.Key)
		}
		// children tile the parent's range exactly
		if len(n.children) > 0 {
			at := n.Start
			for _, c := range n.children {
				cn := f.Nodes[c]
				if cn.Start != at {
					t.Fatalf("%s: child %s starts at %d, want %d", n.Key, cn.Key, cn.Start, at)
				}
				at = cn.End
				if cn.ParentID != n.ID {
					t.Fatalf("%s: parent id %s, want %s", cn.Key, cn.ParentID, n.ID)
				}
			}
			if at != n.End {
				t.Fatalf("%s: children end at %d, want %d", n.Key, at, n.End)
			}
		}
		// every pixel in the range belongs to a leaf under this node
		for _, p := range f.Order[n.Start:n.End] {
			l := int(f.Label[p])
			for l >= 0 && l != i {
				l = f.Nodes[l].parent
			}
			if l != i {
				t.Fatalf("%s: pixel %d labelled outside the node", n.Key, p)
			}
		}
	}
	// the representative point lies in the node
	tab := f.PixelLonLatTable()
	for _, n := range f.Nodes[:50] {
		found := false
		for k := n.Start; k < n.End; k++ {
			if math.Abs(float64(tab[2*k])-n.Centre[0]) < 1e-4 && math.Abs(float64(tab[2*k+1])-n.Centre[1]) < 1e-4 {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s: centre %v not on one of its pixels", n.Key, n.Centre)
		}
	}
	// the area adds up
	root := f.Nodes[f.root()]
	if math.Abs(root.AreaKm2-40000)/40000 > 0.25 {
		t.Errorf("area %.0f km2, asked for 40000", root.AreaKm2)
	}
}

func TestFitDeterministic(t *testing.T) {
	a, _ := fitSmall(t)
	b, _ := fitSmall(t)
	if !reflect.DeepEqual(a.Nodes, b.Nodes) || !reflect.DeepEqual(a.Order, b.Order) {
		t.Fatal("two fits of the same tree differ")
	}
	// row order of the input does not matter
	in := SampleTree("t", 0.03)
	rev := make([]FitInputNode, len(in))
	for i := range in {
		rev[i] = in[len(in)-1-i]
	}
	c, err := RunFit(fitTestWorld(t), rev, FitOptions{Name: "ng", AreaKm2: 40000, TenantID: "ng", HierarchyType: "ADMIN"})
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]FitNode{}
	for _, n := range c.Nodes {
		byKey[n.Key] = n
	}
	for _, n := range a.Nodes {
		m := byKey[n.Key]
		if m.ID != n.ID || m.Name != n.Name || m.Centre != n.Centre || m.End-m.Start != n.End-n.Start {
			t.Fatalf("%s differs when input rows are reversed: %+v vs %+v", n.Key, n, m)
		}
	}
}

func TestFitWeights(t *testing.T) {
	in := []FitInputNode{{Key: "r", Level: "C"}, {Key: "a", Parent: "r", Level: "S", Weight: 3}, {Key: "b", Parent: "r", Level: "S", Weight: 1}}
	f, err := RunFit(fitTestWorld(t), in, FitOptions{AreaKm2: 20000, PixelKm: 2})
	if err != nil {
		t.Fatal(err)
	}
	var a, b float64
	for _, n := range f.Nodes {
		switch n.Key {
		case "a":
			a = n.AreaKm2
		case "b":
			b = n.AreaKm2
		}
	}
	if r := a / b; r < 2.8 || r > 3.2 {
		t.Errorf("area ratio %.2f, want about 3", r)
	}
}

func TestAllocate(t *testing.T) {
	got, err := allocate(10, []float64{1, 1, 100}, []int{2, 1, 1})
	if err != nil {
		t.Fatal(err)
	}
	if got[0] < 2 || got[1] < 1 || got[0]+got[1]+got[2] != 10 {
		t.Fatalf("allocate = %v", got)
	}
	if _, err := allocate(3, []float64{1, 1}, []int{2, 2}); err == nil {
		t.Fatal("expected an error when minimums exceed the total")
	}
}

func TestPicks(t *testing.T) {
	// pinned: SHA-256("point\x00a")[:8]
	s := sha256.Sum256([]byte("point\x00a"))
	if got, want := fmt.Sprintf("%016x", TokenHash("point", "a")), hex.EncodeToString(s[:8]); got != want {
		t.Fatalf("TokenHash = %s, want %s", got, want)
	}
	if PickWeighted([]int{0, 5, 0}, 12345) != 1 {
		t.Fatal("PickWeighted picked a zero weight")
	}
	if d := PickDigits("phone", "x", 25); len(d) != 25 || strings.Trim(d, "0123456789") != "" {
		t.Fatalf("PickDigits = %q", d)
	}
	if p := FillPattern("phone", "x", "+234 9XX XXX XXXX"); len(p) != 17 || !strings.HasPrefix(p, "+234 9") || strings.Contains(p, "X") {
		t.Fatalf("FillPattern = %q", p)
	}
	f, _ := fitSmall(t)
	tab := f.PixelLonLatTable()
	for _, n := range f.Nodes[:200] {
		lon, lat := PickPointIn(tab, n.Start, n.End, f.PixelKm, "tok-"+n.Key)
		x, y := f.Proj.Forward(lon, lat)
		px := int((x - f.X0) / f.PixelKm)
		py := int((y - f.Y0) / f.PixelKm)
		l := int(f.Label[py*f.W+px])
		for l >= 0 && f.Nodes[l].Depth > n.Depth {
			l = f.Nodes[l].parent
		}
		if f.Nodes[l].Key != n.Key {
			t.Fatalf("point for %s fell in %s", n.Key, f.Nodes[l].Key)
		}
	}
}

func TestFitPackFiles(t *testing.T) {
	f, _ := fitSmall(t)
	dir := t.TempDir()
	if err := WriteFitPack(dir, f, fitTestWorld(t)); err != nil {
		t.Fatal(err)
	}
	for _, l := range f.Levels {
		fc := f.LevelGeoJSON(indexOf(f.Levels, l))
		count := 0
		for _, n := range f.Nodes {
			if n.Level == l {
				count++
			}
		}
		if len(fc.Features) != count {
			t.Fatalf("%s: %d features for %d boundaries", l, len(fc.Features), count)
		}
		for _, ft := range fc.Features {
			validGeometry(t, ft.Geometry)
		}
		if _, err := os.Stat(filepath.Join(dir, "geometry", l+".geojson")); err != nil {
			t.Fatal(err)
		}
	}
	// relationships list parents before children
	rows, err := ReadFitInput(filepath.Join(dir, "nodes.jsonl")) // same key/parent/level fields
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if r.Parent != "" && !seen[r.Parent] {
			t.Fatalf("%s listed before its parent", r.Key)
		}
		seen[r.Key] = true
	}
	for _, name := range []string{"fit.json", "pixels.bin", "testvectors.json", "digit/hierarchy.json", "digit/boundaries.jsonl", "digit/relationships.jsonl", "digit/localization.jsonl"} {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || st.Size() == 0 {
			t.Fatalf("%s missing or empty", name)
		}
	}
	if st, _ := os.Stat(filepath.Join(dir, "pixels.bin")); st.Size() != int64(8*len(f.Order)) {
		t.Fatalf("pixels.bin is %d bytes, want %d", st.Size(), 8*len(f.Order))
	}
}

func indexOf(xs []string, v string) int {
	for i, x := range xs {
		if x == v {
			return i
		}
	}
	return -1
}

func TestPronounceable(t *testing.T) {
	v := []rune("eo")
	for _, w := range []string{"Bhmnffsguk", "Brh", "Mgrismggfo", "Bfyyl clan", "Nmgebh"} {
		p := Pronounceable(w, v)
		run := 0
		for i, r := range strings.ToLower(p) {
			if strings.ContainsRune("aeiouy ", r) {
				run = 0
				continue
			}
			run++
			if run > 2 {
				t.Errorf("%s -> %s: cluster at %d", w, p, i)
			}
		}
		if p != Pronounceable(w, v) {
			t.Errorf("%s: not deterministic", w)
		}
		t.Logf("%s -> %s", w, p)
	}
}
