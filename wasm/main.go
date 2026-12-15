//go:build js && wasm
package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/chakshugautam/earth2/core"
)

func main() {
	js.Global().Set("earth2Generate", js.FuncOf(generate))
	js.Global().Set("earth2Check", js.FuncOf(check))
	select {}
}

func generate(this js.Value, args []js.Value) any {
	settingsJSON := "{}"
	if len(args) > 0 {
		settingsJSON = args[0].String()
	}
	seed := "lab"
	if len(args) > 1 {
		seed = args[1].String()
	}
	s := core.DefaultSettings()
	s.Seed = seed
	s.Variant = "lab"
	// parse settings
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
	// write pack to in-memory? Just return summary
	out := map[string]any{
		"cells":       len(p.Grid.Cells),
		"settlements": len(p.Settlements),
		"languages":   len(sim.Languages),
		"living":      len(sim.LivingLanguages()),
		"places":      len(w.Places),
	}
	// include history frame 0 as geojson string
	b, _ := json.Marshal(w)
	_ = b
	return out
}

func check(this js.Value, args []js.Value) any {
	return map[string]any{"ok": true}
}
