package core

import (
	"fmt"
	"math"
	"sort"
)

// Place is one node of the world hierarchy, matching the places.jsonl record.
type Place struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Level      string     `json:"level"`
	Parent     string     `json:"parent"`
	Language   string     `json:"language"`
	Centre     [2]float64 `json:"centre"` // [lon, lat]
	Population int64      `json:"population"`
	Urban      bool       `json:"urban,omitempty"`
	Rural      bool       `json:"rural,omitempty"`
	Founded    int        `json:"founded"`
	Capital    bool       `json:"capital,omitempty"`
}

// World is the full generated world: physical planet, language history and the
// human geography layered on top.
type World struct {
	Settings Settings
	Planet   *Planet
	LangSim  *LanguageSim
	CommIDs  []string
	Places   []Place
	// cell -> place id at the finest (place) level, for convenience
	CellPlace []string
	// cell -> index of the owning country (Places[i] for i < number of
	// countries); every cell has an owner, oceans included
	CellCountry []int
}

const (
	LevelCountry  = "country"
	LevelState    = "state"
	LevelDistrict = "district"
	LevelWard     = "ward"
	LevelPlace    = "place"
)

func newID(seed, kind string, idx int) string {
	return fmt.Sprintf("e2:%s:%s", shortKind(kind), base36(HashUint64(seed, kind+"-id", fmt.Sprint(idx)), 5))
}

func shortKind(k string) string {
	switch k {
	case "country":
		return "ct"
	case "state":
		return "st"
	case "district":
		return "ds"
	case "ward":
		return "wd"
	case "place":
		return "pl"
	}
	return k
}

func cellLonLat(p *Planet, cell int) (float64, float64) {
	return p.Grid.Cells[cell].Lon, p.Grid.Cells[cell].Lat
}

func communityLanguage(sim *LanguageSim, comm int) string {
	return sim.Languages[sim.Communities[comm].Language].ID
}

func communityFoundedYear(s Settings, comm int, sim *LanguageSim) int {
	st := sim.Communities[comm].FoundedStep
	if st < 0 {
		st = 0
	}
	return s.YearOfStep(st)
}

func placeNameForCommunity(sim *LanguageSim, comm int) string {
	c := sim.Communities[comm]
	lang := sim.Languages[c.Language]
	// two roots from the community's modern lexicon
	rng := NewRNG(sim.Settings.Seed, "placename", c.PlaceID)
	i := rng.Intn(len(sim.Lexicon.Words))
	j := rng.Intn(len(sim.Lexicon.Words))
	for j == i {
		j = rng.Intn(len(sim.Lexicon.Words))
	}
	a := ApplyChangesToWord(sim.Lexicon.Words[i], c.Log)
	b := ApplyChangesToWord(sim.Lexicon.Words[j], c.Log)
	// capitalise first letter
	if len(a) > 0 {
		a = string(upperRune(rune(a[0]))) + a[1:]
	}
	if len(b) > 0 {
		b = string(upperRune(rune(b[0]))) + b[1:]
	}
	_ = lang
	return a + b
}

func upperRune(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r - 32
	}
	return r
}

// BuildWorld layers countries, states, districts, wards and places on top of
// the physical planet and language simulation.
func BuildWorld(p *Planet, sim *LanguageSim, commIDs []string) *World {
	s := p.Settings
	w := &World{Settings: s, Planet: p, LangSim: sim, CommIDs: commIDs}
	C := len(sim.Communities)

	// --- countries ---
	// pick country capitals among settlements by score spacing
	countryCaps := pickSpacedSettlements(p, s.Countries)
	// multi-source over country capital cells
	capCells := make([]int, len(countryCaps))
	for i, ci := range countryCaps {
		capCells[i] = p.Settlements[ci].Cell
	}
	_, cellOwner := p.MultiSource(capCells, nil)
	w.CellCountry = cellOwner
	// settlement -> country
	settleCountry := make([]int, C)
	for i := range settleCountry {
		settleCountry[i] = cellOwner[p.Settlements[i].Cell]
		if settleCountry[i] < 0 {
			settleCountry[i] = 0
		}
	}
	// country settlement lists
	countrySettles := make([][]int, len(countryCaps))
	for i := 0; i < C; i++ {
		countrySettles[settleCountry[i]] = append(countrySettles[settleCountry[i]], i)
	}
	// max country settlements
	maxSettles := 0
	for _, cs := range countrySettles {
		if len(cs) > maxSettles {
			maxSettles = len(cs)
		}
	}
	if maxSettles == 0 {
		maxSettles = 1
	}

	// create country places
	countryIDs := make([]string, len(countryCaps))
	for ci := range countryCaps {
		countryIDs[ci] = newID(s.Seed, "country", ci)
		capComm := countryCaps[ci]
		lang := communityLanguage(sim, capComm)
		pop := int64(0)
		for _, si := range countrySettles[ci] {
			pop += p.Settlements[si].Population
		}
		cp := p.Settlements[capComm]
		lon, lat := cellLonLat(p, cp.Cell)
		w.Places = append(w.Places, Place{
			ID:         countryIDs[ci],
			Name:       placeNameForCommunity(sim, capComm),
			Level:      LevelCountry,
			Parent:     "",
			Language:   lang,
			Centre:     [2]float64{lon, lat},
			Population: pop,
			Founded:    communityFoundedYear(s, capComm, sim),
			Capital:    true,
		})
	}

	// --- states ---
	// states per country proportional to settlements, at least 1, total ~4 per country
	statesPerCountry := make([]int, len(countryCaps))
	for ci := range countryCaps {
		n := len(countrySettles[ci])
		// ~1 state per 8 settlements, min 1, max 12
		k := n / 8
		if k < 1 {
			k = 1
		}
		if k > 12 {
			k = 12
		}
		statesPerCountry[ci] = k
	}
	// state capitals and assignment per country
	stateIDOfSettle := make([]int, C) // global state index
	// we'll assign global state indices sequentially
	globalStateIdx := 0
	stateCountry := []int{}
	stateCapComm := []int{}
	// store state ids
	var stateIDs []string
	for ci := range countryCaps {
		cs := countrySettles[ci]
		k := statesPerCountry[ci]
		// pick spaced capitals among cs
		caps := pickSpacedSubset(p, cs, k)
		// multi-source within country: sources = cap cells, allowed = country cells
		allowed := make([]bool, len(p.Grid.Cells))
		for _, cell := range /* country cells */ func() []int {
			// all cells whose country == ci
			var out []int
			for c := 0; c < len(p.Grid.Cells); c++ {
				if cellOwner[c] == ci {
					out = append(out, c)
				}
			}
			return out
		}() {
			allowed[cell] = true
		}
		capCells := make([]int, len(caps))
		for i, si := range caps {
			capCells[i] = p.Settlements[si].Cell
		}
		_, owner := p.MultiSource(capCells, allowed)
		// map settlement -> state local index
		for _, si := range cs {
			loc := owner[p.Settlements[si].Cell]
			if loc < 0 {
				loc = 0
			}
			globalState := globalStateIdx + loc
			stateIDOfSettle[si] = globalState
		}
		for li := 0; li < len(caps); li++ {
			stateCountry = append(stateCountry, ci)
			stateCapComm = append(stateCapComm, caps[li])
			stateIDs = append(stateIDs, newID(s.Seed, "state", globalStateIdx+li))
		}
		globalStateIdx += len(caps)
	}
	// create state places
	for gi := range stateIDs {
		ci := stateCountry[gi]
		capComm := stateCapComm[gi]
		pop := int64(0)
		for _, si := range countrySettles[ci] {
			if stateIDOfSettle[si] == gi {
				pop += p.Settlements[si].Population
			}
		}
		cp := p.Settlements[capComm]
		lon, lat := cellLonLat(p, cp.Cell)
		w.Places = append(w.Places, Place{
			ID:         stateIDs[gi],
			Name:       placeNameForCommunity(sim, capComm),
			Level:      LevelState,
			Parent:     countryIDs[ci],
			Language:   communityLanguage(sim, capComm),
			Centre:     [2]float64{lon, lat},
			Population: pop,
			Founded:    communityFoundedYear(s, capComm, sim),
			Capital:    true,
		})
	}

	// --- districts ---
	// districts per country
	districtCountPerCountry := make([]int, len(countryCaps))
	for ci := range countryCaps {
		n := len(countrySettles[ci])
		k := int(math.Round(510.0 * float64(n) / float64(maxSettles)))
		if k < 1 {
			k = 1
		}
		districtCountPerCountry[ci] = k
	}
	districtIDOfSettle := make([]int, C)
	globalDistrictIdx := 0
	districtCountry := []int{}
	districtCapComm := []int{}
	var districtIDs []string
	for ci := range countryCaps {
		cs := countrySettles[ci]
		k := districtCountPerCountry[ci]
		caps := pickSpacedSubset(p, cs, k)
		allowed := make([]bool, len(p.Grid.Cells))
		for c := 0; c < len(p.Grid.Cells); c++ {
			if cellOwner[c] == ci {
				allowed[c] = true
			}
		}
		capCells := make([]int, len(caps))
		for i, si := range caps {
			capCells[i] = p.Settlements[si].Cell
		}
		_, owner := p.MultiSource(capCells, allowed)
		for _, si := range cs {
			loc := owner[p.Settlements[si].Cell]
			if loc < 0 {
				loc = 0
			}
			districtIDOfSettle[si] = globalDistrictIdx + loc
		}
		for li := range caps {
			districtCountry = append(districtCountry, ci)
			districtCapComm = append(districtCapComm, caps[li])
			districtIDs = append(districtIDs, newID(s.Seed, "district", globalDistrictIdx+li))
		}
		globalDistrictIdx += len(caps)
	}
	// create district places
	for gi := range districtIDs {
		ci := districtCountry[gi]
		capComm := districtCapComm[gi]
		pop := int64(0)
		for si := 0; si < C; si++ {
			if settleCountry[si] == ci && districtIDOfSettle[si] == gi {
				pop += p.Settlements[si].Population
			}
		}
		cp := p.Settlements[capComm]
		lon, lat := cellLonLat(p, cp.Cell)
		// parent state: state of capital
		parentState := stateIDs[stateIDOfSettle[capComm]]
		w.Places = append(w.Places, Place{
			ID:         districtIDs[gi],
			Name:       placeNameForCommunity(sim, capComm),
			Level:      LevelDistrict,
			Parent:     parentState,
			Language:   communityLanguage(sim, capComm),
			Centre:     [2]float64{lon, lat},
			Population: pop,
			Founded:    communityFoundedYear(s, capComm, sim),
		})
	}

	// --- wards ---
	// 2 wards per district
	wardDistrict := []int{}
	wardCapComm := []int{}
	var wardIDs []string
	globalWardIdx := 0
	wardOfSettle := make([]int, C)
	// group settlements by district
	settlesByDistrict := map[int][]int{}
	for si := 0; si < C; si++ {
		settlesByDistrict[districtIDOfSettle[si]] = append(settlesByDistrict[districtIDOfSettle[si]], si)
	}
	for gi := range districtIDs {
		cs := settlesByDistrict[gi]
		if len(cs) == 0 {
			continue
		}
		k := 2
		if len(cs) < 2 {
			k = 1
		}
		caps := pickSpacedSubset(p, cs, k)
		// assign settlements in this district to wards
		allowed := make([]bool, len(p.Grid.Cells))
		for _, si := range cs {
			allowed[p.Settlements[si].Cell] = true
		}
		// include country cells? just settlement cells
		capCells := make([]int, len(caps))
		for i, si := range caps {
			capCells[i] = p.Settlements[si].Cell
		}
		_, owner := p.MultiSource(capCells, allowed)
		for _, si := range cs {
			loc := owner[p.Settlements[si].Cell]
			if loc < 0 {
				loc = 0
			}
			wardOfSettle[si] = globalWardIdx + loc
		}
		for li := range caps {
			wardDistrict = append(wardDistrict, gi)
			wardCapComm = append(wardCapComm, caps[li])
			wardIDs = append(wardIDs, newID(s.Seed, "ward", globalWardIdx+li))
		}
		globalWardIdx += len(caps)
	}
	for gi := range wardIDs {
		capComm := wardCapComm[gi]
		di := wardDistrict[gi]
		pop := int64(0)
		for si := 0; si < C; si++ {
			if wardOfSettle[si] == gi {
				pop += p.Settlements[si].Population
			}
		}
		cp := p.Settlements[capComm]
		lon, lat := cellLonLat(p, cp.Cell)
		w.Places = append(w.Places, Place{
			ID:         wardIDs[gi],
			Name:       placeNameForCommunity(sim, capComm),
			Level:      LevelWard,
			Parent:     districtIDs[di],
			Language:   communityLanguage(sim, capComm),
			Centre:     [2]float64{lon, lat},
			Population: pop,
			Founded:    communityFoundedYear(s, capComm, sim),
		})
	}

	// --- places (settlements) ---
	for i := 0; i < C; i++ {
		st := p.Settlements[i]
		lon, lat := cellLonLat(p, st.Cell)
		lang := communityLanguage(sim, i)
		urban := st.Urban
		rural := !st.Urban
		w.Places = append(w.Places, Place{
			ID:         commIDs[i],
			Name:       placeNameForCommunity(sim, i),
			Level:      LevelPlace,
			Parent:     wardIDs[wardOfSettle[i]],
			Language:   lang,
			Centre:     [2]float64{lon, lat},
			Population: st.Population,
			Urban:      urban,
			Rural:      rural,
			Founded:    communityFoundedYear(s, i, sim),
		})
	}

	// cell -> finest place
	w.CellPlace = make([]string, len(p.Grid.Cells))
	for i := 0; i < C; i++ {
		w.CellPlace[p.Settlements[i].Cell] = commIDs[i]
	}

	return w
}

// pickSpacedSettlements picks n settlement indices spaced by score+distance.
func pickSpacedSettlements(p *Planet, n int) []int {
	C := len(p.Settlements)
	if n >= C {
		out := make([]int, C)
		for i := range out {
			out[i] = i
		}
		return out
	}
	// sort settlements by score desc
	order := make([]int, C)
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		return p.Settlements[order[i]].Score > p.Settlements[order[j]].Score
	})
	chosen := []int{}
	for _, cand := range order {
		ok := true
		for _, c := range chosen {
			if p.Grid.DistKm(p.Settlements[cand].Cell, p.Settlements[c].Cell) < 300 {
				ok = false
				break
			}
		}
		if ok {
			chosen = append(chosen, cand)
			if len(chosen) >= n {
				break
			}
		}
	}
	// fill if needed
	for len(chosen) < n {
		for _, cand := range order {
			if containsInt(chosen, cand) {
				continue
			}
			chosen = append(chosen, cand)
			if len(chosen) >= n {
				break
			}
		}
	}
	return chosen
}

func pickSpacedSubset(p *Planet, settles []int, n int) []int {
	if n >= len(settles) {
		out := append([]int(nil), settles...)
		return out
	}
	// sort by score desc
	order := append([]int(nil), settles...)
	sort.Slice(order, func(i, j int) bool {
		return p.Settlements[order[i]].Score > p.Settlements[order[j]].Score
	})
	chosen := []int{}
	for _, cand := range order {
		ok := true
		for _, c := range chosen {
			if p.Grid.DistKm(p.Settlements[cand].Cell, p.Settlements[c].Cell) < 200 {
				ok = false
				break
			}
		}
		if ok {
			chosen = append(chosen, cand)
			if len(chosen) >= n {
				break
			}
		}
	}
	for len(chosen) < n {
		for _, cand := range order {
			if containsInt(chosen, cand) {
				continue
			}
			chosen = append(chosen, cand)
			if len(chosen) >= n {
				break
			}
		}
	}
	return chosen
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// MultiSource already defined in planet.go

// YearOfStep helper already in settings.go
var _ = math.Sqrt
