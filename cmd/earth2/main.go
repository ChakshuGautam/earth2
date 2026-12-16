package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chakshugautam/earth2/core"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: earth2 <build|check|publish|fit|fit-sample> [flags]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "build":
		buildCmd(os.Args[2:])
	case "check":
		checkCmd(os.Args[2:])
	case "publish":
		publishCmd(os.Args[2:])
	case "fit":
		fitCmd(os.Args[2:])
	case "fit-sample":
		fitSampleCmd(os.Args[2:])
	default:
		fmt.Println("unknown command", os.Args[1])
		os.Exit(2)
	}
}

func buildCmd(args []string) {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	settingsPath := fs.String("settings", "", "settings json")
	outDir := fs.String("out", "world", "output pack dir")
	fs.Parse(args)
	s := core.DefaultSettings()
	if *settingsPath != "" {
		ss, err := core.LoadSettings(*settingsPath)
		if err != nil {
			fmt.Println("load settings:", err)
			os.Exit(1)
		}
		s = ss
	}
	if err := s.Validate(); err != nil {
		fmt.Println("invalid settings:", err)
		os.Exit(1)
	}
	fmt.Printf("building world seed=%s cells=%d settlements=%d\n", s.Seed, 10*s.CellsFreq*s.CellsFreq+2, s.Settlements)
	p, err := core.GeneratePlanet(s)
	if err != nil {
		fmt.Println("planet:", err)
		os.Exit(1)
	}
	ids := make([]string, len(p.Settlements))
	for i := range ids {
		ids[i] = fmt.Sprintf("e2:pl:s%04d", i)
	}
	// assign proper place ids via base36
	for i := range ids {
		ids[i] = "e2:pl:" + core.Base36ID(s.Seed, "place", i)
	}
	sim := core.SimulateLanguages(p, ids)
	w := core.BuildWorld(p, sim, ids)
	if err := core.WritePack(*outDir, w); err != nil {
		fmt.Println("write pack:", err)
		os.Exit(1)
	}
	// write settings used
	data, _ := json.MarshalIndent(s, "", "  ")
	os.WriteFile(filepath.Join(*outDir, "settings.json"), data, 0644)
	fmt.Println("done:", *outDir)
}

func checkCmd(args []string) {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	packDir := fs.String("pack", "", "pack dir")
	fs.Parse(args)
	// For check we rebuild? Instead just validate files exist and run checks by reloading.
	// We'll require a settings.json in pack dir to rebuild.
	settingsPath := filepath.Join(*packDir, "settings.json")
	s, err := core.LoadSettings(settingsPath)
	if err != nil {
		fmt.Println("load settings:", err)
		os.Exit(1)
	}
	p, _ := core.GeneratePlanet(s)
	ids := make([]string, len(p.Settlements))
	for i := range ids {
		ids[i] = "e2:pl:" + core.Base36ID(s.Seed, "place", i)
	}
	sim := core.SimulateLanguages(p, ids)
	w := core.BuildWorld(p, sim, ids)
	res := core.RunChecks(w)
	for _, r := range res.Results {
		status := "PASS"
		if !r.Pass {
			status = "FAIL"
		}
		fmt.Printf("[%s] %s: %s\n", status, r.Name, r.Detail)
	}
	if !res.AllPass() {
		os.Exit(1)
	}
}

func publishCmd(args []string) {
	fs := flag.NewFlagSet("publish", flag.ExitOnError)
	packDir := fs.String("pack", "", "pack dir")
	target := fs.String("target", "web/public/world", "target dir")
	fs.Parse(args)
	// copy pack dir to target
	os.MkdirAll(filepath.Dir(*target), 0755)
	// simple: rename/copy
	fmt.Printf("publish %s -> %s (manual copy)\n", *packDir, *target)
}

// worldFromSettings rebuilds the world from a settings file.
func worldFromSettings(path string) *core.World {
	s := core.DefaultSettings()
	if path != "" {
		ss, err := core.LoadSettings(path)
		if err != nil {
			fmt.Println("load settings:", err)
			os.Exit(1)
		}
		s = ss
	}
	if err := s.Validate(); err != nil {
		fmt.Println("invalid settings:", err)
		os.Exit(1)
	}
	p, err := core.GeneratePlanet(s)
	if err != nil {
		fmt.Println("planet:", err)
		os.Exit(1)
	}
	ids := make([]string, len(p.Settlements))
	for i := range ids {
		ids[i] = "e2:pl:" + core.Base36ID(s.Seed, "place", i)
	}
	sim := core.SimulateLanguages(p, ids)
	return core.BuildWorld(p, sim, ids)
}

func fitCmd(args []string) {
	fs := flag.NewFlagSet("fit", flag.ExitOnError)
	settingsPath := fs.String("settings", "worlds/published.json", "world settings json")
	treePath := fs.String("tree", "", "input tree, JSON lines {key,parent,level,weight?,population?}")
	outDir := fs.String("out", "fit", "output dir")
	o := core.FitOptions{}
	fs.StringVar(&o.Name, "name", "fit", "short fit name used in ids and codes")
	fs.StringVar(&o.Country, "country", "", "Earth-2 country id to carve from (default: smallest that fits)")
	fs.Float64Var(&o.AreaKm2, "area-km2", 0, "land area of the fitted country (0 = whole country)")
	fs.Float64Var(&o.PixelKm, "pixel-km", 0, "pixel size in km (0 = auto)")
	fs.StringVar(&o.TenantID, "tenant", "", "DIGIT tenant id")
	fs.StringVar(&o.HierarchyType, "hierarchy", "ADMIN", "DIGIT hierarchy type")
	fs.StringVar(&o.Locale, "locale", "en_NG", "localisation locale")
	preview := fs.String("preview", "", "also write a PNG preview here")
	previewDepth := fs.Int("preview-depth", 2, "colour the preview by this depth")
	fs.Parse(args)
	if *treePath == "" {
		fmt.Println("-tree is required")
		os.Exit(2)
	}
	in, err := core.ReadFitInput(*treePath)
	if err != nil {
		fmt.Println("read tree:", err)
		os.Exit(1)
	}
	t0 := time.Now()
	w := worldFromSettings(*settingsPath)
	fmt.Printf("world built in %s\n", time.Since(t0).Round(time.Millisecond))
	t1 := time.Now()
	f, err := core.RunFit(w, in, o)
	if err != nil {
		fmt.Println("fit:", err)
		os.Exit(1)
	}
	fmt.Printf("fitted %d nodes onto %s: %dx%d pixels of %.3f km, %d on land, in %s\n",
		len(f.Nodes), f.Country, f.W, f.H, f.PixelKm, len(f.Order), time.Since(t1).Round(time.Millisecond))
	for _, l := range f.Levels {
		fr := f.Fragments()[l]
		fmt.Printf("  %-12s split into pieces: %5.1f%% of boundaries, %5.2f%% of land outside the main piece\n", l, fr[0]*100, fr[1]*100)
	}
	t2 := time.Now()
	if err := core.WriteFitPack(*outDir, f, w); err != nil {
		fmt.Println("write:", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s in %s\n", *outDir, time.Since(t2).Round(time.Millisecond))
	if *preview != "" {
		if err := f.PreviewPNG(*preview, *previewDepth, 1); err != nil {
			fmt.Println("preview:", err)
		}
	}
}

func fitSampleCmd(args []string) {
	fs := flag.NewFlagSet("fit-sample", flag.ExitOnError)
	out := fs.String("out", "tree.jsonl", "output tree")
	seed := fs.String("seed", "sample", "seed")
	scale := fs.Float64("scale", 1, "1 = Nigeria-sized; smaller for quick tests")
	fs.Parse(args)
	rows := core.SampleTree(*seed, *scale)
	fh, err := os.Create(*out)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	enc := json.NewEncoder(fh)
	counts := map[string]int{}
	for _, r := range rows {
		enc.Encode(r)
		counts[r.Level]++
	}
	fh.Close()
	fmt.Println("wrote", *out, counts)
}
