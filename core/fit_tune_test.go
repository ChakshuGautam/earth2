package core

import (
	"fmt"
	"os"
	"testing"
)

// TestFitTune is a manual experiment: FIT_TUNE=1 go test -run FitTune ./core
func TestFitTune(t *testing.T) {
	if os.Getenv("FIT_TUNE") == "" {
		t.Skip("manual")
	}
	w := testWorld(t)
	in := SampleTree("sample", 0.15)
	dir := os.Getenv("FIT_TUNE")
	for _, c := range [][2]float64{{0.18, 0.35}} {
		fitCutAmp, fitCutWave = c[0], c[1]
		f, err := RunFit(w, in, FitOptions{Name: "t", AreaKm2: 200000})
		if err != nil {
			t.Fatal(err)
		}
		fr := f.Fragments()
		fmt.Printf("amp %.2f wave %.2f: ", c[0], c[1])
		for _, l := range f.Levels[1:] {
			fmt.Printf("%s %.1f%%/%.2f%%  ", l, fr[l][0]*100, fr[l][1]*100)
		}
		fmt.Println()
		f.PreviewPNG(fmt.Sprintf("%s/tune-%.2f.png", dir, c[0]), 1, 1)
	}
}

func testWorld(t *testing.T) *World {
	t.Helper()
	s := DefaultSettings()
	s.Seed = "earth2"
	s.CellsFreq = 141
	s.Settlements = 3000
	p, err := GeneratePlanet(s)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(p.Settlements))
	for i := range ids {
		ids[i] = "e2:pl:" + Base36ID(s.Seed, "place", i)
	}
	return BuildWorld(p, SimulateLanguages(p, ids), ids)
}
