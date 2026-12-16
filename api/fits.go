package main

// Fitted countries (see FIT.md): each sub-directory of EARTH2_FIT_DIR is a
// pack written by `earth2 fit`. Files are served as they are; /pick runs the
// same pick functions a transform would run offline, for spot checks and
// small jobs.

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/chakshugautam/earth2/core"
)

type fitPack struct {
	meta   map[string]any
	nodes  []core.FitNode
	byKey  map[string]int
	byID   map[string]int
	pixels []float32
	pxKm   float64
	names  map[string][2][]core.NameFreq
}

type fitStore struct {
	dir   string
	mu    sync.Mutex
	packs map[string]*fitPack
}

var fitName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func (fs *fitStore) list() []string {
	entries, _ := os.ReadDir(fs.dir)
	out := []string{}
	for _, e := range entries {
		if fitName.MatchString(e.Name()) { // directories or links to them
			if _, err := os.Stat(filepath.Join(fs.dir, e.Name(), "fit.json")); err == nil {
				out = append(out, e.Name())
			}
		}
	}
	return out
}

func (fs *fitStore) load(name string) (*fitPack, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if p, ok := fs.packs[name]; ok {
		return p, nil
	}
	dir := filepath.Join(fs.dir, name)
	p := &fitPack{byKey: map[string]int{}, byID: map[string]int{}, names: map[string][2][]core.NameFreq{}}
	data, err := os.ReadFile(filepath.Join(dir, "fit.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &p.meta); err != nil {
		return nil, err
	}
	p.pxKm, _ = p.meta["pixel_km"].(float64)
	fh, err := os.Open(filepath.Join(dir, "nodes.jsonl"))
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var n core.FitNode
		if json.Unmarshal(sc.Bytes(), &n) == nil {
			p.byKey[n.Key] = len(p.nodes)
			p.byID[n.ID] = len(p.nodes)
			p.nodes = append(p.nodes, n)
		}
	}
	fh.Close()
	raw, err := os.ReadFile(filepath.Join(dir, "pixels.bin"))
	if err != nil {
		return nil, err
	}
	p.pixels = make([]float32, len(raw)/4)
	for i := range p.pixels {
		p.pixels[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
	}
	langs, _ := os.ReadDir(filepath.Join(dir, "names"))
	for _, e := range langs {
		var given, sur []core.NameFreq
		f, err := os.Open(filepath.Join(dir, "names", e.Name()))
		if err != nil {
			continue
		}
		s := bufio.NewScanner(f)
		for s.Scan() {
			var row struct {
				Type, Name string
				Freq       int
			}
			if json.Unmarshal(s.Bytes(), &row) != nil {
				continue
			}
			if row.Type == "given" {
				given = append(given, core.NameFreq{Name: row.Name, Freq: row.Freq})
			} else {
				sur = append(sur, core.NameFreq{Name: row.Name, Freq: row.Freq})
			}
		}
		f.Close()
		lang := strings.Replace(strings.TrimSuffix(e.Name(), ".jsonl"), "_", ":", 2)
		p.names[lang] = [2][]core.NameFreq{given, sur}
	}
	if fs.packs == nil {
		fs.packs = map[string]*fitPack{}
	}
	fs.packs[name] = p
	return p, nil
}

func (fs *fitStore) handle(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/v1/fits"), "/")
	if rest == "" {
		writeJSON(w, map[string]any{"fits": fs.list()})
		return
	}
	parts := strings.SplitN(rest, "/", 2)
	name := parts[0]
	if !fitName.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	p, err := fs.load(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sub := ""
	if len(parts) > 1 {
		sub = parts[1]
	}
	switch {
	case sub == "":
		writeJSON(w, p.meta)
	case sub == "nodes":
		fs.nodes(w, r, p)
	case sub == "pick":
		fs.pick(w, r, p)
	case strings.HasPrefix(sub, "geometry/") || strings.HasPrefix(sub, "digit/") || strings.HasPrefix(sub, "names/") || sub == "testvectors.json" || sub == "pixels.bin":
		clean := filepath.Clean(sub)
		if strings.Contains(clean, "..") {
			http.NotFound(w, r)
			return
		}
		path := filepath.Join(fs.dir, name, clean)
		if strings.HasPrefix(sub, "geometry/") && !strings.HasSuffix(path, ".geojson") {
			path += ".geojson"
		}
		switch {
		case strings.HasSuffix(path, ".jsonl"):
			w.Header().Set("Content-Type", "application/x-ndjson")
		case strings.HasSuffix(path, ".bin"):
			w.Header().Set("Content-Type", "application/octet-stream")
		default:
			w.Header().Set("Content-Type", "application/json")
		}
		http.ServeFile(w, r, path)
	default:
		http.NotFound(w, r)
	}
}

// nodes lists fitted boundaries, filtered by level, parent (key or id), key
// or id, paged with limit and offset.
func (fs *fitStore) nodes(w http.ResponseWriter, r *http.Request, p *fitPack) {
	q := r.URL.Query()
	level, parent, key, id := q.Get("level"), q.Get("parent"), q.Get("key"), q.Get("id")
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	out := []core.FitNode{}
	matched := 0
	for _, n := range p.nodes {
		if (level != "" && n.Level != level) || (parent != "" && n.Parent != parent && n.ParentID != parent) ||
			(key != "" && n.Key != key) || (id != "" && n.ID != id) {
			continue
		}
		if matched >= offset && len(out) < limit {
			out = append(out, n)
		}
		matched++
	}
	writeJSON(w, map[string]any{"nodes": out, "total": matched, "offset": offset, "limit": limit})
}

type pickReq struct {
	Node    string   `json:"node"`    // key or id
	Tokens  []string `json:"tokens"`  // one result per token
	Pattern string   `json:"pattern"` // optional, X = digit, e.g. "+234 9XX XXX XXXX"
}

// pick: GET ?node=&token=&pattern= for one, POST {node,tokens,pattern} for up
// to 10,000.
func (fs *fitStore) pick(w http.ResponseWriter, r *http.Request, p *fitPack) {
	var req pickReq
	if r.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
	} else {
		q := r.URL.Query()
		req = pickReq{Node: q.Get("node"), Pattern: q.Get("pattern")}
		if t := q.Get("token"); t != "" {
			req.Tokens = []string{t}
		}
	}
	if len(req.Tokens) == 0 || len(req.Tokens) > 10000 {
		http.Error(w, "give 1 to 10000 tokens", 400)
		return
	}
	i, ok := p.byKey[req.Node]
	if !ok {
		i, ok = p.byID[req.Node]
	}
	if !ok {
		http.Error(w, "unknown node", 404)
		return
	}
	n := p.nodes[i]
	names := p.names[n.Language]
	out := make([]map[string]any, len(req.Tokens))
	for k, tok := range req.Tokens {
		lon, lat := core.PickPointIn(p.pixels, n.Start, n.End, p.pxKm, tok)
		res := map[string]any{"token": tok, "point": []float64{lon, lat}}
		if len(names[0]) > 0 && len(names[1]) > 0 {
			g, s := core.PickPersonName(names[0], names[1], tok)
			res["given"], res["surname"] = g, s
		}
		if req.Pattern != "" {
			res["filled"] = core.FillPattern("phone", tok, req.Pattern)
		}
		out[k] = res
	}
	writeJSON(w, map[string]any{"node": n.ID, "level": n.Level, "language": n.Language, "results": out})
}
