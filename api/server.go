package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	packDir := os.Getenv("EARTH2_PACK_DIR")
	if packDir == "" {
		packDir = "world"
	}
	srv := &Server{PackDir: packDir}
	http.HandleFunc("/v1/worlds", srv.handleWorlds)
	http.HandleFunc("/v1/worlds/", srv.handleWorldPath)
	http.HandleFunc("/v1/people", srv.handlePeople)
	http.HandleFunc("/v1/search", srv.handleSearch)
	fitDir := os.Getenv("EARTH2_FIT_DIR")
	if fitDir == "" {
		fitDir = "fits"
	}
	fits := &fitStore{dir: fitDir}
	http.HandleFunc("/v1/fits", fits.handle)
	http.HandleFunc("/v1/fits/", fits.handle)
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Println("listening on :" + port)
	http.ListenAndServe(":"+port, corsMiddleware(http.DefaultServeMux))
}

type Server struct {
	PackDir string
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) readJSON(rel string, v any) error {
	data, err := os.ReadFile(filepath.Join(s.PackDir, rel))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func (s *Server) readJSONL(rel string) ([]map[string]any, error) {
	data, err := os.ReadFile(filepath.Join(s.PackDir, rel))
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) handleWorlds(w http.ResponseWriter, r *http.Request) {
	manifest, _ := os.ReadFile(filepath.Join(s.PackDir, "manifest.json"))
	var m map[string]any
	json.Unmarshal(manifest, &m)
	writeJSON(w, map[string]any{"worlds": []map[string]any{{"version": "1.0.0", "manifest": m}}})
}

func (s *Server) handleWorldPath(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/worlds/")
	parts := strings.Split(path, "/")
	version := parts[0]
	rest := ""
	if len(parts) > 1 {
		rest = strings.Join(parts[1:], "/")
	}
	switch {
	case rest == "manifest":
		data, _ := os.ReadFile(filepath.Join(s.PackDir, "manifest.json"))
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	case rest == "places":
		rows, _ := s.readJSONL("places.jsonl")
		// filters
		level := r.URL.Query().Get("level")
		parent := r.URL.Query().Get("parent")
		var out []map[string]any
		for _, row := range rows {
			if level != "" && row["level"] != level {
				continue
			}
			if parent != "" && row["parent"] != parent {
				continue
			}
			out = append(out, row)
		}
		writeJSON(w, map[string]any{"places": out})
	case strings.HasPrefix(rest, "places/"):
		id := strings.TrimPrefix(rest, "places/")
		rows, _ := s.readJSONL("places.jsonl")
		for _, row := range rows {
			if row["id"] == id {
				writeJSON(w, row)
				return
			}
		}
		http.NotFound(w, r)
	case rest == "countries":
		rows, _ := s.readJSONL("places.jsonl")
		var out []map[string]any
		for _, row := range rows {
			if row["level"] == "country" {
				out = append(out, row)
			}
		}
		writeJSON(w, map[string]any{"countries": out})
	case rest == "languages":
		rows, _ := s.readJSONL("languages.jsonl")
		writeJSON(w, map[string]any{"languages": rows})
	case strings.HasPrefix(rest, "languages/") && strings.HasSuffix(rest, "/words"):
		id := strings.TrimPrefix(rest, "languages/")
		id = strings.TrimSuffix(id, "/words")
		// find in words.jsonl
		rows, _ := s.readJSONL("words.jsonl")
		// words.jsonl is not jsonl of maps? it is one JSON object per line
		for _, row := range rows {
			if row["language"] == id {
				writeJSON(w, row)
				return
			}
		}
		http.NotFound(w, r)
	case strings.HasPrefix(rest, "languages/"):
		id := strings.TrimPrefix(rest, "languages/")
		rows, _ := s.readJSONL("languages.jsonl")
		for _, row := range rows {
			if row["id"] == id {
				writeJSON(w, row)
				return
			}
		}
		http.NotFound(w, r)
	case strings.HasPrefix(rest, "history/"):
		year := strings.TrimPrefix(rest, "history/")
		data, err := os.ReadFile(filepath.Join(s.PackDir, "history", year+".geojson"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	case strings.HasPrefix(rest, "geometry/"):
		level := strings.TrimPrefix(rest, "geometry/")
		level = strings.TrimSuffix(level, ".geojson")
		data, err := os.ReadFile(filepath.Join(s.PackDir, "geometry", level+".geojson"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	default:
		http.NotFound(w, r)
	}
	_ = version
}

func (s *Server) handlePeople(w http.ResponseWriter, r *http.Request) {
	count, _ := strconv.Atoi(r.URL.Query().Get("count"))
	if count <= 0 {
		count = 10
	}
	if count > 10000 {
		count = 10000
	}
	seed := r.URL.Query().Get("seed")
	if seed == "" {
		seed = "demo"
	}
	// load names from the first language pack
	givenNames, surnames := loadNames(s.PackDir)
	if len(givenNames) == 0 {
		givenNames = []string{"Ari", "Bex", "Cal", "Dex"}
	}
	if len(surnames) == 0 {
		surnames = []string{"Smith", "Jones"}
	}
	// load places for district assignment
	places, _ := s.readJSONL("places.jsonl")
	var districts []string
	for _, pl := range places {
		if pl["level"] == "district" {
			districts = append(districts, fmt.Sprint(pl["id"]))
		}
	}
	if len(districts) == 0 {
		districts = []string{"d0"}
	}
	people := make([]map[string]any, count)
	for i := 0; i < count; i++ {
		gn := givenNames[hmacIndex(seed, "given", i, len(givenNames))]
		sn := surnames[hmacIndex(seed, "surname", i, len(surnames))]
		dist := districts[hmacIndex(seed, "district", i, len(districts))]
		age := 18 + hmacIndex(seed, "age", i, 68)
		people[i] = map[string]any{
			"id":        fmt.Sprintf("e2:person:%s:%d", seed, i),
			"given":     gn,
			"surname":   sn,
			"full_name": gn + " " + sn,
			"district":  dist,
			"age":       age,
			"age_band":  fmt.Sprintf("%d-%d", (age/10)*10, (age/10)*10+9),
		}
	}
	writeJSON(w, map[string]any{"people": people, "count": count, "seed": seed})
}

func loadNames(packDir string) ([]string, []string) {
	entries, _ := os.ReadDir(filepath.Join(packDir, "names"))
	var given, surnames []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(packDir, "names", e.Name()))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var m map[string]any
			if err := json.Unmarshal([]byte(line), &m); err != nil {
				continue
			}
			nm, _ := m["name"].(string)
			typ, _ := m["type"].(string)
			if typ == "given" {
				given = append(given, nm)
			} else if typ == "surname" {
				surnames = append(surnames, nm)
			}
		}
		// one language file is enough
		if len(given) > 0 && len(surnames) > 0 {
			break
		}
	}
	return given, surnames
}

func hmacIndex(seed, attr string, i, mod int) int {
	if mod <= 0 {
		return 0
	}
	mac := hmac.New(sha256.New, []byte(seed+":earth2-people"))
	mac.Write([]byte(fmt.Sprintf("%s|%d", attr, i)))
	h := mac.Sum(nil)
	v := 0
	for _, b := range h[:4] {
		v = v*256 + int(b)
	}
	return v % mod
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(r.URL.Query().Get("q"))
	rows, _ := s.readJSONL("places.jsonl")
	var out []map[string]any
	for _, row := range rows {
		name, _ := row["name"].(string)
		if q != "" && !strings.Contains(strings.ToLower(name), q) {
			continue
		}
		out = append(out, row)
		if len(out) >= 50 {
			break
		}
	}
	writeJSON(w, map[string]any{"results": out})
}
