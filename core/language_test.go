package core

import (
	"testing"
)

func TestConceptsAndLexicon(t *testing.T) {
	if len(Concepts) != NumConcepts {
		t.Fatalf("concepts=%d want %d", len(Concepts), NumConcepts)
	}
	seen := map[string]bool{}
	for _, c := range Concepts {
		if seen[c] {
			t.Fatalf("duplicate concept %q", c)
		}
		seen[c] = true
	}
	if len(Rules) != 30 {
		t.Fatalf("rules=%d want 30", len(Rules))
	}
	anc := BuildAncestorLexicon("earth2-test")
	if len(anc.Words) != NumConcepts {
		t.Fatalf("lexicon words=%d", len(anc.Words))
	}
}

func labSim(t *testing.T, seed string) (*Planet, *LanguageSim) {
	t.Helper()
	p, err := GeneratePlanet(LabSettings(seed))
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(p.Settlements))
	for i := range ids {
		ids[i] = "e2:pl:" + Base36ID(p.Settings.Seed, "place", i)
	}
	sim := SimulateLanguages(p, ids)
	return p, sim
}

func TestLanguageReplay(t *testing.T) {
	p, sim := labSim(t, "earth2-replay")
	if len(sim.Communities) != p.Settings.Settlements {
		t.Fatalf("communities=%d", len(sim.Communities))
	}
	for _, c := range sim.Communities {
		got := ReplayWords(sim.Lexicon.Words, c.Log)
		if len(got) != len(c.Words) {
			t.Fatalf("community %d replay length mismatch", c.Index)
		}
		for i := range got {
			if got[i] != c.Words[i] {
				t.Fatalf("community %d concept %s replay %q != %q", c.Index, Concepts[i], got[i], c.Words[i])
			}
		}
	}
}

func TestLanguageGeography(t *testing.T) {
	pos := 0
	for _, seed := range []string{"earth2-a", "earth2-b", "earth2-c", "earth2-d", "earth2-e", "earth2-f", "earth2-g", "earth2-h", "earth2-i", "earth2-j"} {
		s := LabSettings(seed)
		p, err := GeneratePlanet(s)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]string, len(p.Settlements))
		for i := range ids {
			ids[i] = "e2:pl:" + Base36ID(s.Seed, "place", i)
		}
		sim := SimulateLanguages(p, ids)
		rt, rs, _ := GeographyMetrics(p, sim, 64)
		t.Logf("seed=%s rhoTravel=%.3f rhoStraight=%.3f diff=%+.3f", seed, rt, rs, rt-rs)
		if rt > rs {
			pos++
		}
	}
	t.Logf("positive diff: %d/10", pos)
	if pos < 8 {
		t.Fatalf("only %d/10 seeds show travel advantage (need >=8)", pos)
	}
}

func TestLanguageControl(t *testing.T) {
	// Flat control planet: advantage should disappear.
	s := LabSettings("earth2-ctrl")
	s.FlatControl = true
	p, err := GeneratePlanet(s)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(p.Settlements))
	for i := range ids {
		ids[i] = "e2:pl:" + Base36ID(s.Seed, "place", i)
	}
	sim := SimulateLanguages(p, ids)
	rt, rs, _ := GeographyMetrics(p, sim, 64)
	t.Logf("control rhoTravel=%.3f rhoStraight=%.3f diff=%+.3f", rt, rs, rt-rs)
	if rt-rs > 0.05 {
		t.Fatalf("control planet shows spurious advantage %.3f", rt-rs)
	}
}

func TestLanguageVariety(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	s := PublishedSettings("earth2")
	p, err := GeneratePlanet(s)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(p.Settlements))
	for i := range ids {
		ids[i] = "e2:pl:" + Base36ID(s.Seed, "place", i)
	}
	sim := SimulateLanguages(p, ids)
	living := len(sim.LivingLanguages())
	t.Logf("published living languages=%d", living)
	if living < 6 || living > 20 {
		t.Fatalf("living languages=%d (need 6-20)", living)
	}
}
