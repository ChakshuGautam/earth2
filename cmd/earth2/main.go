package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/chakshugautam/earth2/core"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: earth2 <build|check|publish> [flags]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "build":
		buildCmd(os.Args[2:])
	case "check":
		checkCmd(os.Args[2:])
	case "publish":
		publishCmd(os.Args[2:])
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
