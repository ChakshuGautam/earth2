package core

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Concepts is the fixed list of 200 root meanings shared by every language.
var Concepts = []string{
	"river", "stone", "mountain", "hill", "valley", "forest", "tree", "leaf", "root", "branch",
	"seed", "flower", "grass", "earth", "sand", "dust", "mud", "path", "field", "garden",
	"water", "fire", "sun", "moon", "star", "sky", "cloud", "rain", "wind", "snow",
	"ice", "sea", "lake", "storm", "thunder", "lightning", "fog", "frost", "wave", "stream",
	"house", "door", "wall", "roof", "hearth", "village", "town", "market", "bridge", "road",
	"boat", "canoe", "net", "pot", "bowl", "spoon", "knife", "axe", "hoe", "spear",
	"gold", "silver", "iron", "salt", "milk", "honey", "bread", "meat", "soup", "oil",
	"grain", "fruit", "egg", "blood", "bone", "hair", "skin", "wool", "clay", "ash",
	"dog", "cat", "cow", "goat", "sheep", "horse", "bird", "fish", "snake", "lizard",
	"frog", "lion", "elephant", "monkey", "bee", "ant", "fly", "mosquito", "rat", "bat",
	"eagle", "owl", "parrot", "crocodile", "turtle", "feather", "horn", "tail", "wing", "nest",
	"mother", "father", "child", "son", "daughter", "brother", "sister", "grandmother", "grandfather", "wife",
	"husband", "friend", "guest", "chief", "priest", "healer", "smith", "farmer", "fisher", "hunter",
	"weaver", "trader", "singer", "drummer", "stranger", "neighbour", "family", "clan", "tribe", "kin",
	"head", "eye", "ear", "nose", "mouth", "tooth", "tongue", "hand", "foot", "heart",
	"neck", "back", "belly", "shoulder", "finger", "knee", "liver", "throat", "beard", "voice",
	"walk", "run", "swim", "sit", "stand", "see", "hear", "speak", "eat", "drink",
	"give", "take", "come", "go", "know", "think", "want", "sleep", "dream", "die",
	"live", "love", "fear", "laugh", "cry", "sing", "dance", "work", "rest", "play",
	"build", "break", "open", "close", "cook", "wash", "weave", "count", "fall", "rise",
}

// NumConcepts is the number of root words per language.
const NumConcepts = 200

var conceptIndex = func() map[string]int {
	m := make(map[string]int, len(Concepts))
	for i, c := range Concepts {
		m[c] = i
	}
	return m
}()

// ConceptIndex returns the index of a concept, or -1.
func ConceptIndex(name string) int {
	if i, ok := conceptIndex[name]; ok {
		return i
	}
	return -1
}

// Phonology is the sound inventory of a language.
type Phonology struct {
	Consonants []string `json:"consonants"`
	Vowels     []string `json:"vowels"`
	Syllables  []string `json:"syllables"`
}

// AncestorPhonology is the phonology of the proto-language.
var AncestorPhonology = Phonology{
	Consonants: []string{"p", "t", "k", "b", "d", "g", "m", "n", "s", "l", "r", "w", "y", "h"},
	Vowels:     []string{"a", "e", "i", "o", "u"},
	Syllables:  []string{"CV", "CVC", "V"},
}

// Rule is one plausible historical sound change. From and To list sounds
// position by position: every sound in From is rewritten to the sound at the
// same position in To, or deleted when To is empty. A single sound in To is
// written for every sound in From. Context restricts where the change applies;
// it is evaluated on the word as it stood before the rule.
type Rule struct {
	ID      string
	Desc    string
	From    string
	To      string
	Context string
}

// Rules is the list of 30 sound changes available to every community. Most
// changes affect a natural class of sounds, as real sound changes do, so a
// handful of changes visibly separates two dialects.
var Rules = []Rule{
	{"STOP_VOICE", "voiceless stops become voiced between vowels", "ptk", "bdg", "intervocalic"},
	{"STOP_SPIRANT", "voiceless stops become fricatives", "ptk", "fsh", "any"},
	{"STOP_DEVOICE", "voiced stops become voiceless word-finally", "bdg", "ptk", "final"},
	{"VOICED_LENITE", "voiced stops lenite between vowels", "bdg", "vry", "intervocalic"},
	{"VELAR_PALATAL", "velars palatalise before front vowels", "kg", "sy", "before_front"},
	{"CORONAL_PALATAL", "coronals palatalise before front vowels", "td", "sr", "before_front"},
	{"S_DEBUCC", "s becomes h word-initially", "s", "h", "initial"},
	{"S_RHOTAC", "s becomes r between vowels", "s", "r", "intervocalic"},
	{"LIQUID_SWAP", "l and r swap between vowels", "lr", "rl", "intervocalic"},
	{"GLIDE_LOSS", "glides are lost before a matching vowel", "wy", "", "before_matching"},
	{"GLIDE_FORT", "glides become stops word-initially", "wy", "bg", "initial"},
	{"H_LOSS", "h is lost everywhere", "h", "", "any"},
	{"H_FORT", "h becomes k word-initially", "h", "k", "initial"},
	{"NASAL_FINAL_LOSS", "nasals are lost word-finally", "nm", "", "final"},
	{"NASAL_ASSIM", "n assimilates to a following labial", "n", "m", "before_labial"},
	{"STOP_LOSS", "voiced stops are lost between vowels", "bdg", "", "intervocalic"},
	{"FINAL_STOP_LOSS", "voiceless stops are lost word-finally", "ptk", "", "final"},
	{"E_RAISE", "e raises to i", "e", "i", "any"},
	{"I_LOWER", "i lowers to e", "i", "e", "any"},
	{"O_RAISE", "o raises to u", "o", "u", "any"},
	{"U_LOWER", "u lowers to o", "u", "o", "any"},
	{"A_FRONT", "a fronts to e", "a", "e", "any"},
	{"A_BACK", "a backs to o", "a", "o", "any"},
	{"MID_RAISE", "mid vowels raise", "eo", "iu", "any"},
	{"MID_LOWER", "mid vowels lower to a", "eo", "a", "any"},
	{"HIGH_LOWER", "high vowels lower to mid", "iu", "eo", "any"},
	{"APOCOPE", "final vowels are lost", "aeiou", "", "final"},
	{"FINAL_A_O", "final a becomes o", "a", "o", "final"},
	{"INITIAL_VOWEL_LOSS", "initial vowels are lost", "aeiou", "", "initial"},
	{"SYNCOPE", "word-medial vowels are lost", "aeiou", "", "medial"},
}

var ruleIndex = func() map[string]int {
	m := make(map[string]int, len(Rules))
	for i, r := range Rules {
		m[r.ID] = i
	}
	return m
}()

// RuleByID looks up a rule.
func RuleByID(id string) (Rule, bool) {
	if i, ok := ruleIndex[id]; ok {
		return Rules[i], true
	}
	return Rule{}, false
}

func isVowelRune(r rune) bool {
	switch r {
	case 'a', 'e', 'i', 'o', 'u':
		return true
	}
	return false
}

func applyRuleWord(word string, r Rule) string {
	rs := []rune(word)
	from := []rune(r.From)
	to := []rune(r.To)
	// replacement reports the sound written for a matched From sound.
	replacement := func(ch rune) (rune, bool) {
		for k, f := range from {
			if f != ch {
				continue
			}
			switch {
			case len(to) == 0:
				return 0, true
			case len(to) == len(from):
				return to[k], true
			case len(to) == 1:
				return to[0], true
			}
			return ch, false
		}
		return ch, false
	}
	out := make([]rune, 0, len(rs)+2)
	for i, ch := range rs {
		rep, matched := replacement(ch)
		if !matched {
			out = append(out, ch)
			continue
		}
		apply := false
		switch r.Context {
		case "any":
			apply = true
		case "initial":
			apply = i == 0
		case "final":
			apply = i == len(rs)-1
		case "medial":
			apply = i > 0 && i < len(rs)-1
		case "intervocalic":
			apply = i > 0 && i < len(rs)-1 && isVowelRune(rs[i-1]) && isVowelRune(rs[i+1])
		case "before_front":
			apply = i+1 < len(rs) && (rs[i+1] == 'i' || rs[i+1] == 'e')
		case "before_back":
			apply = i+1 < len(rs) && (rs[i+1] == 'u' || rs[i+1] == 'o')
		case "before_matching":
			apply = i+1 < len(rs) && ((ch == 'w' && (rs[i+1] == 'u' || rs[i+1] == 'o')) || (ch == 'y' && (rs[i+1] == 'i' || rs[i+1] == 'e')))
		case "before_labial":
			apply = i+1 < len(rs) && (rs[i+1] == 'p' || rs[i+1] == 'b' || rs[i+1] == 'm')
		}
		if !apply {
			out = append(out, ch)
			continue
		}
		if rep != 0 {
			out = append(out, rep)
		}
	}
	return string(out)
}

// applyRuleChecked applies a rule to a lexicon, rejecting changes that leave a
// word shorter than two sounds or make more than 10% of roots collide.
func applyRuleChecked(words []string, r Rule) ([]string, bool) {
	out := make([]string, len(words))
	for i, w := range words {
		nw := applyRuleWord(w, r)
		if len([]rune(nw)) < 2 {
			return nil, false
		}
		out[i] = nw
	}
	seen := make(map[string]int, len(out))
	for _, w := range out {
		seen[w]++
	}
	collided := 0
	for _, n := range seen {
		if n > 1 {
			collided += n
		}
	}
	if float64(collided)/float64(len(out)) > 0.10 {
		return nil, false
	}
	return out, true
}

func levenshteinRunes(a, b []rune) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	cur := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			v := prev[j] + 1
			if cur[j-1]+1 < v {
				v = cur[j-1] + 1
			}
			if prev[j-1]+cost < v {
				v = prev[j-1] + cost
			}
			cur[j] = v
		}
		prev, cur = cur, prev
	}
	return prev[lb]
}

// WordDist is the normalised edit distance between two word forms (0..1).
func WordDist(a, b string) float64 {
	if a == b {
		return 0
	}
	ra, rb := []rune(a), []rune(b)
	m := len(ra)
	if len(rb) > m {
		m = len(rb)
	}
	if m == 0 {
		return 0
	}
	return float64(levenshteinRunes(ra, rb)) / float64(m)
}

// LexiconDist is the mean normalised sound difference over the 200 roots.
func LexiconDist(a, b []string) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	if n == 0 {
		return 0
	}
	sum := 0.0
	for i := 0; i < n; i++ {
		sum += WordDist(a[i], b[i])
	}
	return sum / float64(n)
}

// AncestorLexicon holds the 200 root words of the proto-language.
type AncestorLexicon struct {
	Concepts []string
	Words    []string
}

// BuildAncestorLexicon generates the ancestor roots from the seed.
func BuildAncestorLexicon(seed string) *AncestorLexicon {
	rng := NewRNG(seed, "ancestor-lexicon")
	cons := []rune("ptkbdgmnslrwyh")
	vows := []rune("aeiou")
	words := make([]string, 0, NumConcepts)
	for len(words) < NumConcepts {
		nSyl := 2
		if rng.Float64() < 0.3 {
			nSyl = 3
		}
		var sb strings.Builder
		for s := 0; s < nSyl; s++ {
			// Vowels may not follow vowels across syllable boundaries.
			last := byte(0)
			if sb.Len() > 0 {
				b := sb.String()
				last = b[len(b)-1]
			}
			roll := rng.Float64()
			switch {
			case roll < 0.50:
				if isVowelByte(last) {
					sb.WriteRune(cons[rng.Intn(len(cons))])
				}
				sb.WriteRune(cons[rng.Intn(len(cons))])
				sb.WriteRune(vows[rng.Intn(len(vows))])
			case roll < 0.85:
				if isVowelByte(last) {
					sb.WriteRune(cons[rng.Intn(len(cons))])
				}
				sb.WriteRune(cons[rng.Intn(len(cons))])
				sb.WriteRune(vows[rng.Intn(len(vows))])
				if rng.Float64() < 0.5 {
					// Final consonant, avoiding geminates of the same sound.
					c := cons[rng.Intn(len(cons))]
					if sb.Len() > 0 && sb.String()[sb.Len()-1] != byte(c) {
						sb.WriteRune(c)
					}
				}
			default:
				if !isVowelByte(last) && sb.Len() == 0 {
					sb.WriteRune(vows[rng.Intn(len(vows))])
				} else {
					sb.WriteRune(cons[rng.Intn(len(cons))])
					sb.WriteRune(vows[rng.Intn(len(vows))])
				}
			}
		}
		w := sb.String()
		if len([]rune(w)) < 3 || len([]rune(w)) > 9 {
			continue
		}
		ok := true
		for _, old := range words {
			if WordDist(w, old) <= 0.34 {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		words = append(words, w)
	}
	return &AncestorLexicon{Concepts: append([]string(nil), Concepts...), Words: words}
}

func isVowelByte(b byte) bool {
	switch b {
	case 'a', 'e', 'i', 'o', 'u':
		return true
	}
	return false
}

// Event is one sound change or borrowed word in a community's history log.
type Event struct {
	Step       int    `json:"step"`
	Year       int    `json:"year"`
	Type       string `json:"type"` // "change" or "borrow"
	Rule       string `json:"rule,omitempty"`
	Concept    string `json:"concept,omitempty"`
	Form       string `json:"form,omitempty"`
	Source     string `json:"source,omitempty"`
	sourceIdx  int
	conceptIdx int
}

// Community is a settlement and its language history.
type Community struct {
	Index       int
	Settlement  int
	Cell        int
	PlaceID     string
	Parent      int
	FoundedStep int
	DistOrigin  float64
	Language    int // index into LanguageSim.Languages
	Log         []Event
	Words       []string
}

// ReplayWords reconstructs modern words from the ancestor roots and a
// community's saved events in date order.
func ReplayWords(ancestor []string, log []Event) []string {
	words := append([]string(nil), ancestor...)
	for _, ev := range log {
		switch ev.Type {
		case "change":
			r, ok := RuleByID(ev.Rule)
			if !ok {
				continue
			}
			for i, w := range words {
				words[i] = applyRuleWord(w, r)
			}
		case "borrow":
			ci := ev.conceptIdx
			if ev.Concept != "" {
				if k := ConceptIndex(ev.Concept); k >= 0 {
					ci = k
				}
			}
			if ci >= 0 && ci < len(words) {
				words[ci] = ev.Form
			}
		}
	}
	return words
}

// ReplayUpTo reconstructs a community's words at a given step (events with
// Step <= upto), with concept indices resolved from names if needed.
func ReplayUpTo(ancestor []string, log []Event, upto int) []string {
	words := append([]string(nil), ancestor...)
	for i := range log {
		ev := log[i]
		if ev.Step > upto {
			break
		}
		applyEvent(&words, &ev)
	}
	return words
}

func applyEvent(words *[]string, ev *Event) {
	switch ev.Type {
	case "change":
		r, ok := RuleByID(ev.Rule)
		if !ok {
			return
		}
		for i, w := range *words {
			(*words)[i] = applyRuleWord(w, r)
		}
	case "borrow":
		ci := ev.conceptIdx
		if k := ConceptIndex(ev.Concept); k >= 0 {
			ci = k
		}
		if ci >= 0 && ci < len(*words) {
			(*words)[ci] = ev.Form
		}
	}
}

// ApplyChangesToWord applies every change event in a log to a word (borrow
// events do not touch place names). Used for place names.
func ApplyChangesToWord(word string, log []Event) string {
	for _, ev := range log {
		if ev.Type != "change" {
			continue
		}
		r, ok := RuleByID(ev.Rule)
		if !ok {
			continue
		}
		word = applyRuleWord(word, r)
	}
	return word
}

// Language is one node of the language tree (the ancestor or a living
// language).
type Language struct {
	ID            string
	Name          string
	Parent        int
	Ancestor      int
	Family        int
	StartYear     int
	EndYear       int
	Living        bool
	IsAncestor    bool
	Sounds        Phonology
	Custom        string
	CoreCommunity int
	Communities   []int
	FamilyID      string
}

// AdjEdge is a contact edge between two neighbouring communities with its
// travel cost.
type AdjEdge struct {
	A    int
	B    int
	Cost float64
	Dist float64 // lexicon distance between the two communities
}

// LanguageSim is the result of the language-history simulation.
type LanguageSim struct {
	Settings    Settings
	Lexicon     *AncestorLexicon
	Communities []Community
	Languages   []Language // index 0 is the ancestor
	Families    int
	Edges       []AdjEdge
	Origin      int
	SpreadSteps int
	MaxDist     float64
	AncestorID  string
}

// langIDFor derives a content-free, permanent-looking ID for a language.
func (l *LanguageSim) langIDFor(salt string, used map[string]bool) string {
	for i := 0; ; i++ {
		id := "e2:lg:" + base36(HashUint64(l.Settings.Seed, "language-id", salt, fmt.Sprint(i)), 5)
		if !used[id] {
			used[id] = true
			return id
		}
	}
}

func hasRuleInLog(log []Event, id string) bool {
	for _, ev := range log {
		if ev.Type == "change" && ev.Rule == id {
			return true
		}
	}
	return false
}

func logRuleSet(log []Event) map[string]bool {
	m := map[string]bool{}
	for _, ev := range log {
		if ev.Type == "change" {
			m[ev.Rule] = true
		}
	}
	return m
}

// SimulateLanguages spreads the ancestor language across the settlements,
// evolves sound changes and contact borrowing, groups communities into living
// languages and families, and records everything needed for replay.
func SimulateLanguages(p *Planet, commIDs []string) *LanguageSim {
	s := p.Settings
	g := p.Grid
	steps := s.NumSteps()
	anc := BuildAncestorLexicon(s.Seed)
	C := len(p.Settlements)

	sim := &LanguageSim{Settings: s, Lexicon: anc}
	sim.Communities = make([]Community, C)
	cellToComm := make(map[int]int, C)
	for i, st := range p.Settlements {
		sim.Communities[i] = Community{Index: i, Settlement: i, Cell: st.Cell, Parent: -1, PlaceID: commIDs[i], Language: -1}
		cellToComm[st.Cell] = i
	}

	// Travel-cost Voronoi: each cell belongs to the community that reaches it
	// most cheaply.
	srcs := make([]int, C)
	for i := range srcs {
		srcs[i] = sim.Communities[i].Cell
	}
	vDist, vOwner := p.MultiSource(srcs, nil)

	// Contact graph between neighbouring communities.
	type key struct{ a, b int }
	best := map[key]float64{}
	for c := 0; c < len(g.Cells); c++ {
		for _, nb := range g.Cells[c].Neigh {
			if nb <= c {
				continue
			}
			a, b := vOwner[c], vOwner[nb]
			if a == b || a < 0 || b < 0 {
				continue
			}
			if a > b {
				a, b = b, a
			}
			cost := vDist[c] + p.EdgeCost(c, nb) + vDist[nb]
			k := key{a, b}
			if old, ok := best[k]; !ok || cost < old {
				best[k] = cost
			}
		}
	}
	edges := make([]AdjEdge, 0, len(best))
	for k, cost := range best {
		edges = append(edges, AdjEdge{A: k.a, B: k.b, Cost: cost})
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].A != edges[j].A {
			return edges[i].A < edges[j].A
		}
		return edges[i].B < edges[j].B
	})

	// Origin.
	origin := s.OriginCommunity
	if origin < 0 || origin >= C {
		if s.OriginLon != nil && s.OriginLat != nil {
			target := LatLonToVec(*s.OriginLat, *s.OriginLon)
			bd := math.Inf(1)
			origin = 0
			for i := range sim.Communities {
				d := AngleKm(g.Cells[sim.Communities[i].Cell].Pos, target)
				if d < bd-1e-9 {
					bd = d
					origin = i
				}
			}
		} else {
			origin = 0
			for i := range p.Settlements {
				if p.Settlements[i].Score > p.Settlements[origin].Score {
					origin = i
				}
			}
		}
	}
	sim.Origin = origin

	// Spread tree: shortest path from the origin's cell; a community's parent
	// is the last community on its shortest path from the origin.
	distO, pred := p.DijkstraFromCell(sim.Communities[origin].Cell)
	maxD := 0.0
	for i := range sim.Communities {
		d := distO[sim.Communities[i].Cell]
		sim.Communities[i].DistOrigin = d
		if d > maxD {
			maxD = d
		}
	}
	sim.MaxDist = maxD
	for i := range sim.Communities {
		if i == origin {
			continue
		}
		cur := pred[sim.Communities[i].Cell]
		parent := -1
		for cur >= 0 {
			if ci, ok := cellToComm[cur]; ok {
				parent = ci
				break
			}
			cur = pred[cur]
		}
		if parent < 0 {
			parent = origin
		}
		sim.Communities[i].Parent = parent
	}
	spreadSteps := int(math.Round(s.SpreadFraction * float64(steps)))
	if spreadSteps < 1 {
		spreadSteps = 1
	}
	sim.SpreadSteps = spreadSteps
	for i := range sim.Communities {
		c := &sim.Communities[i]
		if i == origin {
			c.FoundedStep = 0
			c.Words = append([]string(nil), anc.Words...)
			continue
		}
		st := 1
		if maxD > 0 {
			st = 1 + int(math.Floor(c.DistOrigin/maxD*float64(spreadSteps)+1e-9))
		}
		if st > spreadSteps {
			st = spreadSteps
		}
		if c.Parent >= 0 && st < sim.Communities[c.Parent].FoundedStep {
			st = sim.Communities[c.Parent].FoundedStep
		}
		c.FoundedStep = st
	}

	// Order communities so parents are always founded before their children.
	foundedOrder := make([]int, C)
	for i := range foundedOrder {
		foundedOrder[i] = i
	}
	sort.Slice(foundedOrder, func(i, j int) bool {
		a, b := sim.Communities[foundedOrder[i]], sim.Communities[foundedOrder[j]]
		if a.DistOrigin != b.DistOrigin {
			return a.DistOrigin < b.DistOrigin
		}
		return a.Index < b.Index
	})

	innovRng := NewRNG(s.Seed, "language-innovation")
	contactRng := NewRNG(s.Seed, "language-contact")

	// Contact probability as a function of travel cost.
	contactCosts := make([]float64, len(edges))
	for i := range edges {
		contactCosts[i] = edges[i].Cost
	}
	sort.Float64s(contactCosts)
	medianCost := 0.0
	if len(contactCosts) > 0 {
		medianCost = contactCosts[len(contactCosts)/2]
	}
	contactScale := s.ContactScaleKm
	contactBase := 0.0
	if s.ContactSpread > 0 && medianCost > 0 {
		contactScale = s.ContactSpread * medianCost
		contactBase = medianCost
	}
	if contactScale <= 0 {
		contactScale = 1
	}
	contactProb := func(cost float64) float64 {
		p := s.ContactRate * math.Exp(-(cost-contactBase)/contactScale)
		if p > 1 {
			return 1
		}
		if p < 0 {
			return 0
		}
		return p
	}

	for t := 1; t <= steps; t++ {
		year := s.YearOfStep(t)
		// Founding: copy the parent's log and words.
		for _, ci := range foundedOrder {
			c := &sim.Communities[ci]
			if c.FoundedStep != t || ci == origin {
				continue
			}
			par := &sim.Communities[c.Parent]
			c.Log = append([]Event(nil), par.Log...)
			c.Words = append([]string(nil), par.Words...)
		}

		applyChange := func(ci int, r Rule, srcIdx int) bool {
			c := &sim.Communities[ci]
			if hasRuleInLog(c.Log, r.ID) {
				return false
			}
			out, ok := applyRuleChecked(c.Words, r)
			if !ok {
				return false
			}
			c.Words = out
			ev := Event{Step: t, Year: year, Type: "change", Rule: r.ID, sourceIdx: srcIdx}
			if srcIdx >= 0 {
				ev.Source = sim.Communities[srcIdx].PlaceID
			}
			c.Log = append(c.Log, ev)
			return true
		}

		// Innovations.
		for ci := 0; ci < C; ci++ {
			if sim.Communities[ci].FoundedStep > t {
				continue
			}
			if innovRng.Float64() >= s.ChangeRate {
				continue
			}
			ri := innovRng.Intn(len(Rules))
			applyChange(ci, Rules[ri], -1)
		}

		// Contact between neighbours. The reach of contact is measured
		// relative to the median cost of reaching a neighbouring community, so
		// the same settings behave consistently in worlds of different
		// community density.
		for ei := range edges {
			e := &edges[ei]
			a, b := e.A, e.B
			if sim.Communities[a].FoundedStep > t || sim.Communities[b].FoundedStep > t {
				continue
			}
			prob := contactProb(e.Cost)
			if contactRng.Float64() >= prob {
				continue
			}
			srcIdx, rcvr := a, b
			if contactRng.Float64() < 0.5 {
				srcIdx, rcvr = b, a
			}
			passed := false
			if contactRng.Float64() < 0.55 {
				srcLog := sim.Communities[srcIdx].Log
				rcvrSet := logRuleSet(sim.Communities[rcvr].Log)
				// Prefer recent changes, then fall back to any missing rule.
				var cand [][2]int // (rule index, log position)
				for li := len(srcLog) - 1; li >= 0; li-- {
					ev := srcLog[li]
					if ev.Type == "change" && ev.Step >= t-4 && !rcvrSet[ev.Rule] {
						if ri, ok := ruleIndex[ev.Rule]; ok {
							cand = append(cand, [2]int{ri, li})
						}
					}
				}
				if len(cand) == 0 {
					for li := len(srcLog) - 1; li >= 0; li-- {
						ev := srcLog[li]
						if ev.Type == "change" && !rcvrSet[ev.Rule] {
							if ri, ok := ruleIndex[ev.Rule]; ok {
								cand = append(cand, [2]int{ri, li})
							}
						}
					}
				}
				if len(cand) > 0 {
					ch := cand[contactRng.Intn(len(cand))]
					if applyChange(rcvr, Rules[ch[0]], srcIdx) {
						passed = true
					}
				}
			}
			if passed {
				continue
			}
			// Borrow one word.
			k := contactRng.Intn(len(anc.Words))
			form := sim.Communities[srcIdx].Words[k]
			if form != sim.Communities[rcvr].Words[k] {
				sim.Communities[rcvr].Words[k] = form
				sim.Communities[rcvr].Log = append(sim.Communities[rcvr].Log, Event{
					Step: t, Year: year, Type: "borrow", Concept: Concepts[k], Form: form,
					Source: sim.Communities[srcIdx].PlaceID, sourceIdx: srcIdx, conceptIdx: k,
				})
			}
		}
	}

	// Fix up concept indices in logs (borrow events copied from parents keep
	// their Concept string; indices are resolved by ReplayWords).
	for i := range sim.Communities {
		for j := range sim.Communities[i].Log {
			ev := &sim.Communities[i].Log[j]
			if ev.Type == "borrow" && ev.conceptIdx == 0 && ev.Concept != "" {
				ev.conceptIdx = ConceptIndex(ev.Concept)
			}
		}
	}

	// Distances on contact edges.
	for i := range edges {
		e := &edges[i]
		e.Dist = LexiconDist(sim.Communities[e.A].Words, sim.Communities[e.B].Words)
	}
	sim.Edges = edges

	// Group communities into languages and families with adjacency-constrained
	// average-linkage clustering (UPGMA) over the contact graph.
	langCluster := aggCluster(C, edges, s.LanguageThreshold)
	famCluster := aggCluster(C, edges, s.FamilyThreshold)

	compMembers := map[int][]int{}
	for i := 0; i < C; i++ {
		compMembers[langCluster[i]] = append(compMembers[langCluster[i]], i)
	}
	roots := make([]int, 0, len(compMembers))
	for r := range compMembers {
		roots = append(roots, r)
	}
	// Core community of a component: earliest founded, then nearest origin.
	coreOf := func(members []int) int {
		core := members[0]
		for _, ci := range members[1:] {
			a, b := sim.Communities[ci], sim.Communities[core]
			if a.FoundedStep < b.FoundedStep || (a.FoundedStep == b.FoundedStep && (a.DistOrigin < b.DistOrigin || (a.DistOrigin == b.DistOrigin && ci < core))) {
				core = ci
			}
		}
		return core
	}
	sort.Slice(roots, func(i, j int) bool {
		ca := coreOf(compMembers[roots[i]])
		cb := coreOf(compMembers[roots[j]])
		a, b := sim.Communities[ca], sim.Communities[cb]
		if a.FoundedStep != b.FoundedStep {
			return a.FoundedStep < b.FoundedStep
		}
		if a.DistOrigin != b.DistOrigin {
			return a.DistOrigin < b.DistOrigin
		}
		return ca < cb
	})

	usedIDs := map[string]bool{}
	// Ancestor language at index 0.
	ancID := "e2:lg:" + base36(HashUint64(s.Seed, "language-id", "ancestor"), 5)
	usedIDs[ancID] = true
	sim.AncestorID = ancID
	ancestorLang := Language{
		ID: ancID, Name: "Proto", Parent: -1, Ancestor: 0, Family: 0,
		StartYear: -s.LanguageYears, EndYear: -s.LanguageYears, Living: false, IsAncestor: true,
		Sounds: AncestorPhonology, Custom: "patronymic", CoreCommunity: origin,
	}
	sim.Languages = []Language{ancestorLang}

	compToLang := map[int]int{}
	for _, r := range roots {
		compToLang[r] = len(sim.Languages) + len(compToLang)
	}
	// Families: assign a stable index and ID per family cluster in language order.
	famIdx := map[int]int{}
	famID := map[int]string{}
	for _, r := range roots {
		fr := famCluster[coreOf(compMembers[r])]
		if _, ok := famIdx[fr]; !ok {
			famIdx[fr] = len(famIdx)
			famID[fr] = "e2:fm:" + base36(HashUint64(s.Seed, "family-id", fmt.Sprint(famIdx[fr])), 5)
		}
	}
	sim.Families = len(famIdx)

	for _, r := range roots {
		members := append([]int(nil), compMembers[r]...)
		sort.Ints(members)
		core := coreOf(members)
		li := len(sim.Languages)

		// Parent language: walk up the spread tree from the core community
		// until reaching a community in another language.
		parLang := 0
		cur := sim.Communities[core].Parent
		for steps2 := 0; cur >= 0 && steps2 < C; steps2++ {
			if langCluster[cur] != r {
				parLang = compToLang[langCluster[cur]]
				break
			}
			cur = sim.Communities[cur].Parent
		}
		fr := famCluster[core]
		lang := Language{
			ID: "", Name: "", Parent: parLang, Ancestor: 0, Family: famIdx[fr], FamilyID: famID[fr],
			StartYear: s.YearOfStep(sim.Communities[core].FoundedStep), EndYear: 0, Living: true,
			Sounds: soundsForLog(sim.Communities[core].Log), Custom: "", CoreCommunity: core, Communities: members,
		}
		lang.ID = sim.langIDFor(fmt.Sprintf("lang-%d", li), usedIDs)
		customs := []string{"patronymic", "placename", "clan"}
		lang.Custom = customs[HashIntn(3, s.Seed, "custom", lang.ID)]
		sim.Languages = append(sim.Languages, lang)
	}
	// Ancestor's end year: when the first daughter language begins.
	if len(sim.Languages) > 1 {
		sim.Languages[0].EndYear = sim.Languages[1].StartYear
	} else {
		sim.Languages[0].EndYear = 0
	}
	for _, r := range roots {
		li := compToLang[r]
		for _, m := range compMembers[r] {
			sim.Communities[m].Language = li
		}
	}
	return sim
}

// soundsForLog returns the sound inventory produced by a log.
func soundsForLog(log []Event) Phonology {
	cons := append([]string(nil), AncestorPhonology.Consonants...)
	vows := append([]string(nil), AncestorPhonology.Vowels...)
	hasC := map[string]bool{}
	hasV := map[string]bool{}
	for _, c := range cons {
		hasC[c] = true
	}
	for _, v := range vows {
		hasV[v] = true
	}
	for _, ev := range log {
		if ev.Type != "change" {
			continue
		}
		r, ok := RuleByID(ev.Rule)
		if !ok {
			continue
		}
		for _, ch := range r.To {
			s := string(ch)
			if isVowelRune(ch) {
				if !hasV[s] {
					hasV[s] = true
					vows = append(vows, s)
				}
			} else if !hasC[s] {
				hasC[s] = true
				cons = append(cons, s)
			}
		}
	}
	return Phonology{Consonants: cons, Vowels: vows, Syllables: append([]string(nil), AncestorPhonology.Syllables...)}
}

// SnapshotLabels groups communities by their words at a given step using the
// same contact edges and threshold. It returns, for each community, the index
// of the present-day language that contains its snapshot cluster's core
// community (so labels stay stable through time), or -1 if not yet founded.
func (sim *LanguageSim) SnapshotLabels(step int) []int {
	C := len(sim.Communities)
	words := make([][]string, C)
	founded := make([]bool, C)
	for i := 0; i < C; i++ {
		if sim.Communities[i].FoundedStep > step {
			continue
		}
		founded[i] = true
		words[i] = ReplayUpTo(sim.Lexicon.Words, sim.Communities[i].Log, step)
	}
	th := sim.Settings.LanguageThreshold
	active := make([]AdjEdge, 0, len(sim.Edges))
	for _, e := range sim.Edges {
		if !founded[e.A] || !founded[e.B] {
			continue
		}
		d := LexiconDist(words[e.A], words[e.B])
		active = append(active, AdjEdge{A: e.A, B: e.B, Dist: d})
	}
	clusters := aggCluster(C, active, th)
	coreOf := func(members []int) int {
		core := members[0]
		for _, ci := range members[1:] {
			if sim.Communities[ci].FoundedStep < sim.Communities[core].FoundedStep ||
				(sim.Communities[ci].FoundedStep == sim.Communities[core].FoundedStep && ci < core) {
				core = ci
			}
		}
		return core
	}
	groups := map[int][]int{}
	for i := 0; i < C; i++ {
		if founded[i] {
			groups[clusters[i]] = append(groups[clusters[i]], i)
		}
	}
	label := map[int]int{}
	for cid, members := range groups {
		core := coreOf(members)
		label[cid] = sim.Communities[core].Language
	}
	out := make([]int, C)
	for i := 0; i < C; i++ {
		if !founded[i] {
			out[i] = -1
		} else {
			out[i] = label[clusters[i]]
		}
	}
	return out
}

// LivingLanguages returns indices of living languages, in language order.
func (sim *LanguageSim) LivingLanguages() []int {
	var out []int
	for i, l := range sim.Languages {
		if l.Living {
			out = append(out, i)
		}
	}
	return out
}
