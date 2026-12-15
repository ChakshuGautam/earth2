package core

import (
	"sort"
)

// NameFreq is a name with a relative frequency (higher = more common).
type NameFreq struct {
	Name string `json:"name"`
	Freq int    `json:"freq"`
}

// LanguageNames builds given names and surnames for one language.
func LanguageNames(sim *LanguageSim, langIdx int) (given []NameFreq, surnames []NameFreq) {
	lang := sim.Languages[langIdx]
	rng := NewRNG(sim.Settings.Seed, "names", lang.ID)
	words := langWords(sim, langIdx) // modern words of the core community
	if len(words) == 0 {
		words = sim.Lexicon.Words
	}

	// Given names: short, 2-3 syllable, derived from roots.
	givenSet := map[string]bool{}
	for len(givenSet) < 220 {
		a := words[rng.Intn(len(words))]
		b := ""
		if rng.Float64() < 0.6 {
			b = words[rng.Intn(len(words))]
		}
		name := a
		if b != "" {
			// take first 2-3 chars of b
			rb := []rune(b)
			n := 2 + rng.Intn(2)
			if n > len(rb) {
				n = len(rb)
			}
			name = a + string(rb[:n])
		}
		// lowercase, capitalise
		name = capitalise(name)
		if len([]rune(name)) < 3 || len([]rune(name)) > 12 {
			continue
		}
		givenSet[name] = true
	}
	given = make([]NameFreq, 0, len(givenSet))
	for n := range givenSet {
		given = append(given, NameFreq{Name: n, Freq: 1})
	}
	sort.Slice(given, func(i, j int) bool { return given[i].Name < given[j].Name })
	// assign zipf frequencies
	for i := range given {
		given[i].Freq = 1000 / (i + 1)
		if given[i].Freq < 1 {
			given[i].Freq = 1
		}
	}

	// Surnames: ensure >= 5000 distinct.
	surnameSet := map[string]bool{}
	custom := lang.Custom
	suffixes := []string{}
	switch custom {
	case "patronymic":
		suffixes = []string{"sen", "son", "ovic", "ez", "i", "ov", "dottir"}
	case "placename":
		suffixes = []string{"ton", "by", "burg", "field", "ham", "stowe", "wick"}
	case "clan":
		suffixes = []string{"ak", "ik", "uk", "an", "en", " clan", "vi"}
	default:
		suffixes = []string{"i", "a", "o"}
	}
	for len(surnameSet) < 5200 {
		a := words[rng.Intn(len(words))]
		b := ""
		if rng.Float64() < 0.5 {
			b = words[rng.Intn(len(words))]
		}
		base := a
		if b != "" {
			rb := []rune(b)
			n := 2 + rng.Intn(2)
			if n > len(rb) {
				n = len(rb)
			}
			base = a + string(rb[:n])
		}
		suf := suffixes[rng.Intn(len(suffixes))]
		name := capitalise(base) + suf
		if len([]rune(name)) < 4 || len([]rune(name)) > 16 {
			continue
		}
		surnameSet[name] = true
	}
	surnames = make([]NameFreq, 0, len(surnameSet))
	for n := range surnameSet {
		surnames = append(surnames, NameFreq{Name: n, Freq: 1})
	}
	sort.Slice(surnames, func(i, j int) bool { return surnames[i].Name < surnames[j].Name })
	for i := range surnames {
		surnames[i].Freq = 5000 / (i + 1)
		if surnames[i].Freq < 1 {
			surnames[i].Freq = 1
		}
	}
	return
}

func langWords(sim *LanguageSim, langIdx int) []string {
	lang := sim.Languages[langIdx]
	core := lang.CoreCommunity
	if core >= 0 && core < len(sim.Communities) {
		return sim.Communities[core].Words
	}
	return sim.Lexicon.Words
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] -= 32
	}
	return string(r)
}
