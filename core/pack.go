package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type LangRecord struct {
	ID            string    `json:"id"`
	Parent        string    `json:"parent"`
	Ancestor      string    `json:"ancestor"`
	Family        string    `json:"family"`
	StartYear     int       `json:"start_year"`
	EndYear       int       `json:"end_year"`
	Living        bool      `json:"living"`
	IsAncestor    bool      `json:"is_ancestor"`
	Sounds        Phonology `json:"sounds"`
	Custom        string    `json:"custom"`
	CoreCommunity int       `json:"core_community"`
}

type ChangeRecord struct {
	Community string `json:"community"`
	Language  string `json:"language"`
	Year      int    `json:"year"`
	Step      int    `json:"step"`
	Type      string `json:"type"`
	Rule      string `json:"rule,omitempty"`
	Concept   string `json:"concept,omitempty"`
	Form      string `json:"form,omitempty"`
	Source    string `json:"source,omitempty"`
}

type WordsRecord struct {
	Language string   `json:"language"`
	Concepts []string `json:"concepts"`
	Ancestor []string `json:"ancestor"`
	Words    []string `json:"words"`
}

func WritePack(dir string, w *World) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for _, sub := range []string{"geometry", "names", "history"} {
		os.MkdirAll(filepath.Join(dir, sub), 0755)
	}
	sim := w.LangSim
	s := w.Settings

	// places.jsonl
	placesFile := filepath.Join(dir, "places.jsonl")
	f, _ := os.Create(placesFile)
	enc := json.NewEncoder(f)
	for _, pl := range w.Places {
		enc.Encode(pl)
	}
	f.Close()

	// languages.jsonl
	lf, _ := os.Create(filepath.Join(dir, "languages.jsonl"))
	lenc := json.NewEncoder(lf)
	for _, l := range sim.Languages {
		parent := ""
		if l.Parent >= 0 && l.Parent < len(sim.Languages) {
			parent = sim.Languages[l.Parent].ID
		}
		anc := sim.AncestorID
		_ = anc
		lr := LangRecord{
			ID: l.ID, Parent: parent, Ancestor: sim.AncestorID,
			Family: l.FamilyID, StartYear: l.StartYear, EndYear: l.EndYear,
			Living: l.Living, IsAncestor: l.IsAncestor, Sounds: l.Sounds, Custom: l.Custom,
			CoreCommunity: l.CoreCommunity,
		}
		lenc.Encode(lr)
	}
	lf.Close()

	// words.jsonl (one record per language)
	wf, _ := os.Create(filepath.Join(dir, "words.jsonl"))
	wenc := json.NewEncoder(wf)
	for _, l := range sim.Languages {
		core := l.CoreCommunity
		var words []string
		if core >= 0 && core < len(sim.Communities) {
			words = sim.Communities[core].Words
		}
		if words == nil {
			words = sim.Lexicon.Words
		}
		rec := WordsRecord{
			Language: l.ID,
			Concepts: append([]string(nil), sim.Lexicon.Concepts...),
			Ancestor: append([]string(nil), sim.Lexicon.Words...),
			Words:    append([]string(nil), words...),
		}
		wenc.Encode(rec)
	}
	wf.Close()

	// changes.jsonl
	cf, _ := os.Create(filepath.Join(dir, "changes.jsonl"))
	cenc := json.NewEncoder(cf)
	for ci, c := range sim.Communities {
		lang := ""
		if c.Language >= 0 && c.Language < len(sim.Languages) {
			lang = sim.Languages[c.Language].ID
		}
		for _, ev := range c.Log {
			cr := ChangeRecord{
				Community: c.PlaceID,
				Language:  lang,
				Year:      ev.Year,
				Step:      ev.Step,
				Type:      ev.Type,
				Rule:      ev.Rule,
				Concept:   ev.Concept,
				Form:      ev.Form,
				Source:    ev.Source,
			}
			cenc.Encode(cr)
		}
		_ = ci
	}
	cf.Close()

	// names/{language}.jsonl
	for _, l := range sim.Languages {
		given, surnames := LanguageNames(sim, indexOfLanguage(sim, l.ID))
		nf, _ := os.Create(filepath.Join(dir, "names", safeName(l.ID)+".jsonl"))
		nenc := json.NewEncoder(nf)
		for _, g := range given {
			nenc.Encode(map[string]any{"type": "given", "name": g.Name, "freq": g.Freq})
		}
		for _, su := range surnames {
			nenc.Encode(map[string]any{"type": "surname", "name": su.Name, "freq": su.Freq})
		}
		nf.Close()
	}

	// geometry per level
	levels := []string{LevelCountry, LevelState, LevelDistrict, LevelWard, LevelPlace}
	for _, lvl := range levels {
		labels := make([]int, len(w.Planet.Grid.Cells))
		for i := range labels {
			labels[i] = -1
		}
		// map cell -> place index at this level
		// build by walking finest place up to level
		// simpler: assign each settlement's cells to its ancestor at level
		for si := 0; si < len(sim.Communities); si++ {
			// find place for this settlement
		}
		// We'll instead label cells by nearest settlement's ancestor at level.
		// Build settlement -> ancestor place id at level.
		settleAncestor := make([]string, len(sim.Communities))
		for si := 0; si < len(sim.Communities); si++ {
			pid := w.CommIDs[si]
			// walk up
			cur := pid
			for {
				// find place
				pl := findPlace(w, cur)
				if pl == nil {
					break
				}
				if pl.Level == lvl {
					settleAncestor[si] = pl.ID
					break
				}
				if pl.Parent == "" {
					break
				}
				cur = pl.Parent
			}
		}
		// label cells: use language voronoi? For geography levels, use settlement voronoi by travel cost.
		// Reuse sim? We'll assign each cell to nearest settlement (travel cost) then map to ancestor.
		srcs := make([]int, len(sim.Communities))
		for i := range srcs {
			srcs[i] = w.Planet.Settlements[i].Cell
		}
		_, owner := w.Planet.MultiSource(srcs, w.Planet.Land) // land only: seas stay unclaimed
		for c := 0; c < len(w.Planet.Grid.Cells); c++ {
			si := owner[c]
			if si < 0 || si >= len(settleAncestor) {
				continue
			}
			aid := settleAncestor[si]
			if aid == "" {
				continue
			}
			// map aid to a numeric label
		}
		// numeric labels
		idToNum := map[string]int{}
		nextNum := 0
		cellLabel := make([]int, len(w.Planet.Grid.Cells))
		for i := range cellLabel {
			cellLabel[i] = -1
		}
		for c := 0; c < len(w.Planet.Grid.Cells); c++ {
			si := owner[c]
			if si < 0 || si >= len(sim.Communities) {
				continue
			}
			aid := settleAncestor[si]
			if aid == "" {
				continue
			}
			if _, ok := idToNum[aid]; !ok {
				idToNum[aid] = nextNum
				nextNum++
			}
			cellLabel[c] = idToNum[aid]
		}
		fc := RegionsFromLabels(w.Planet.Grid, cellLabel, func(lab int) map[string]any {
			// reverse lookup
			for aid, n := range idToNum {
				if n == lab {
					pl := findPlace(w, aid)
					name := aid
					if pl != nil {
						name = pl.Name
					}
					return map[string]any{"id": aid, "name": name, "level": lvl}
				}
			}
			return map[string]any{"level": lvl}
		})
		// write
		gf, _ := os.Create(filepath.Join(dir, "geometry", lvl+".geojson"))
		json.NewEncoder(gf).Encode(fc)
		gf.Close()
	}

	// land mask, so land that no region claims still renders as land
	{
		lab := make([]int, len(w.Planet.Grid.Cells))
		for c := range lab {
			lab[c] = -1
			if w.Planet.Land[c] {
				lab[c] = 0
			}
		}
		fc := RegionsFromLabels(w.Planet.Grid, lab, func(int) map[string]any { return map[string]any{"level": "land"} })
		gf, _ := os.Create(filepath.Join(dir, "geometry", "land.geojson"))
		json.NewEncoder(gf).Encode(fc)
		gf.Close()
	}

	// terrain: per-cell physical geography for client-side rendering
	{
		tf, _ := os.Create(filepath.Join(dir, "terrain.json"))
		json.NewEncoder(tf).Encode(BuildTerrain(w.Planet))
		tf.Close()
	}

	// roads: routed between settlements over the terrain
	{
		rf, _ := os.Create(filepath.Join(dir, "geometry", "roads.geojson"))
		json.NewEncoder(rf).Encode(RoadsGeoJSON(w.Planet, BuildRoads(w.Planet)))
		rf.Close()
	}

	// history frames
	for y := 0; y <= s.LanguageYears; y += 500 {
		step := s.StepOfYear(y)
		if step < 0 {
			step = 0
		}
		if step > s.NumSteps() {
			step = s.NumSteps()
		}
		labels := sim.SnapshotLabels(step)
		// map community language label to numeric
		// SnapshotLabels returns language index per community; convert to cell labels via settlement voronoi
		// Build cell -> language id
		srcs := make([]int, len(sim.Communities))
		for i := range srcs {
			srcs[i] = w.Planet.Settlements[i].Cell
		}
		_, owner := w.Planet.MultiSource(srcs, w.Planet.Land) // land only: seas stay unclaimed
		cellLang := make([]int, len(w.Planet.Grid.Cells))
		for i := range cellLang {
			cellLang[i] = -1
		}
		idToNum := map[int]int{}
		nextNum := 0
		for c := 0; c < len(w.Planet.Grid.Cells); c++ {
			si := owner[c]
			if si < 0 || si >= len(sim.Communities) {
				continue
			}
			li := labels[si]
			if li < 0 {
				continue
			}
			if _, ok := idToNum[li]; !ok {
				idToNum[li] = nextNum
				nextNum++
			}
			cellLang[c] = idToNum[li]
		}
		fc := RegionsFromLabels(w.Planet.Grid, cellLang, func(lab int) map[string]any {
			for li, n := range idToNum {
				if n == lab && li >= 0 && li < len(sim.Languages) {
					return map[string]any{"language": sim.Languages[li].ID, "name": sim.Languages[li].ID}
				}
			}
			return map[string]any{}
		})
		hf, _ := os.Create(filepath.Join(dir, "history", fmt.Sprintf("%d.geojson", y)))
		json.NewEncoder(hf).Encode(fc)
		hf.Close()
	}

	// manifest.json
	files := []string{}
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		if rel == "manifest.json" {
			return nil
		}
		files = append(files, rel)
		return nil
	})
	sort.Strings(files)
	manifestFiles := []map[string]any{}
	for _, rel := range files {
		data, _ := os.ReadFile(filepath.Join(dir, rel))
		h := sha256.Sum256(data)
		manifestFiles = append(manifestFiles, map[string]any{
			"path":   rel,
			"size":   len(data),
			"sha256": hex.EncodeToString(h[:]),
		})
	}
	manifest := map[string]any{
		"version":  "1.0.0",
		"seed":     s.Seed,
		"settings": s,
		"counts": map[string]any{
			"cells":       len(w.Planet.Grid.Cells),
			"settlements": len(w.Planet.Settlements),
			"places":      len(w.Places),
			"languages":   len(sim.Languages),
			"living":      len(sim.LivingLanguages()),
		},
		"files": manifestFiles,
	}
	mf, _ := os.Create(filepath.Join(dir, "manifest.json"))
	json.NewEncoder(mf).Encode(manifest)
	mf.Close()

	// safeName helper used
	_ = strings.ReplaceAll
	return nil
}

func findPlace(w *World, id string) *Place {
	for i := range w.Places {
		if w.Places[i].ID == id {
			return &w.Places[i]
		}
	}
	return nil
}

func indexOfLanguage(sim *LanguageSim, id string) int {
	for i, l := range sim.Languages {
		if l.ID == id {
			return i
		}
	}
	return 0
}

func safeName(id string) string {
	return strings.ReplaceAll(id, ":", "_")
}

var _ = os.MkdirAll
