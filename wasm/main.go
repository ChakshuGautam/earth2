//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/chakshugautam/earth2/core"
)

func main() {
	js.Global().Set("earth2Generate", js.FuncOf(generate))
	select {}
}

func generate(this js.Value, args []js.Value) any {
	settingsJSON := "{}"
	seed := "lab"
	if len(args) > 0 {
		settingsJSON = args[0].String()
	}
	if len(args) > 1 {
		seed = args[1].String()
	}
	s := core.DefaultSettings()
	s.Seed = seed
	s.Variant = "lab"
	var m map[string]any
	if err := json.Unmarshal([]byte(settingsJSON), &m); err == nil {
		if v, ok := m["cells_freq"].(float64); ok {
			s.CellsFreq = int(v)
		}
		if v, ok := m["settlements"].(float64); ok {
			s.Settlements = int(v)
		}
		if v, ok := m["plates"].(float64); ok {
			s.Plates = int(v)
		}
		if v, ok := m["land_share"].(float64); ok {
			s.LandShare = v
		}
		if v, ok := m["change_rate"].(float64); ok {
			s.ChangeRate = v
		}
		if v, ok := m["contact_rate"].(float64); ok {
			s.ContactRate = v
		}
		if v, ok := m["contact_spread"].(float64); ok {
			s.ContactSpread = v
		}
		if v, ok := m["origin_lon"].(float64); ok {
			s.OriginLon = &v
		}
		if v, ok := m["origin_lat"].(float64); ok {
			s.OriginLat = &v
		}
	}
	p, err := core.GeneratePlanet(s)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	ids := make([]string, len(p.Settlements))
	for i := range ids {
		ids[i] = "e2:pl:" + core.Base36ID(s.Seed, "place", i)
	}
	sim := core.SimulateLanguages(p, ids)
	w := core.BuildWorld(p, sim, ids)

	// Country geometry
	countryLabels := make([]int, len(p.Grid.Cells))
	for i := range countryLabels {
		countryLabels[i] = -1
	}
	// map cells to country via settlement voronoi
	srcs := make([]int, len(sim.Communities))
	for i := range srcs {
		srcs[i] = p.Settlements[i].Cell
	}
	_, owner := p.MultiSource(srcs, p.Land) // land only: seas stay unclaimed
	settleCountry := make([]int, len(sim.Communities))
	for i := range sim.Communities {
		// find country of settlement i
		for _, pl := range w.Places {
			if pl.Level == "place" && pl.ID == ids[i] {
				// walk up
				cur := pl.Parent
				for cur != "" {
					pp := findPlaceW(w, cur)
					if pp == nil {
						break
					}
					if pp.Level == "country" {
						// map country id to index
						for ci, cpl := range w.Places {
							if cpl.ID == pp.ID && cpl.Level == "country" {
								settleCountry[i] = ci
							}
						}
						break
					}
					cur = pp.Parent
				}
				break
			}
		}
	}
	for c := 0; c < len(p.Grid.Cells); c++ {
		si := owner[c]
		if si < 0 || si >= len(sim.Communities) {
			continue
		}
		countryLabels[c] = settleCountry[si]
	}
	countryFC := core.RegionsFromLabels(p.Grid, countryLabels, func(lab int) map[string]any {
		if lab >= 0 && lab < len(w.Places) {
			return map[string]any{"name": w.Places[lab].Name, "level": "country"}
		}
		return map[string]any{}
	})

	// Language geometry (frame 0 = present)
	langLabels := sim.SnapshotLabels(sim.Settings.NumSteps())
	// map community lang label to cell
	cellLang := make([]int, len(p.Grid.Cells))
	for i := range cellLang {
		cellLang[i] = -1
	}
	idToNum := map[int]int{}
	nextNum := 0
	for c := 0; c < len(p.Grid.Cells); c++ {
		si := owner[c]
		if si < 0 || si >= len(sim.Communities) {
			continue
		}
		li := langLabels[si]
		if li < 0 {
			continue
		}
		if _, ok := idToNum[li]; !ok {
			idToNum[li] = nextNum
			nextNum++
		}
		cellLang[c] = idToNum[li]
	}
	langFC := core.RegionsFromLabels(p.Grid, cellLang, func(lab int) map[string]any {
		for li, n := range idToNum {
			if n == lab && li >= 0 && li < len(sim.Languages) {
				return map[string]any{"language": sim.Languages[li].ID}
			}
		}
		return map[string]any{}
	})

	landLabels := make([]int, len(p.Grid.Cells))
	for c := range landLabels {
		landLabels[c] = -1
		if p.Land[c] {
			landLabels[c] = 0
		}
	}
	landFC := core.RegionsFromLabels(p.Grid, landLabels, func(int) map[string]any { return map[string]any{"level": "land"} })
	landJSON, _ := json.Marshal(landFC)

	terrainJSON, _ := json.Marshal(core.BuildTerrain(p))
	roadsJSON, _ := json.Marshal(core.RoadsGeoJSON(p, core.BuildRoads(p)))
	countryJSON, _ := json.Marshal(countryFC)
	langJSON, _ := json.Marshal(langFC)

	return map[string]any{
		"cells":           len(p.Grid.Cells),
		"settlements":     len(p.Settlements),
		"languages":       len(sim.Languages),
		"living":          len(sim.LivingLanguages()),
		"countryGeoJSON":  string(countryJSON),
		"landGeoJSON":     string(landJSON),
		"terrainJSON":     string(terrainJSON),
		"roadsGeoJSON":    string(roadsJSON),
		"languageGeoJSON": string(langJSON),
	}
}

func findPlaceW(w *core.World, id string) *core.Place {
	for i := range w.Places {
		if w.Places[i].ID == id {
			return &w.Places[i]
		}
	}
	return nil
}
