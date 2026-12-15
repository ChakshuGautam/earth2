package core

import "math"

// Terrain is the per-cell physical geography a client needs to render the
// planet at any zoom: it interpolates between cells and adds procedural
// detail, so only the coarse simulation result is shipped.
type Terrain struct {
	Biomes []string `json:"biomes"` // index -> biome name
	// Per-cell columns, indexed by cell ID.
	Lat    []float64 `json:"lat"`
	Lon    []float64 `json:"lon"`
	Height []float64 `json:"height"` // km relative to sea level (negative = ocean depth)
	Biome  []int     `json:"biome"`
	// TempSea is the mean annual temperature (C) reduced to sea level; the
	// client applies LapseRate to its own detailed height, so snow lines and
	// tree lines follow mountains at every zoom.
	TempSea   []float64 `json:"temp_sea"`
	Rain      []float64 `json:"rain"` // annual precipitation index, 0..1
	LapseRate float64   `json:"lapse_rate"`
	Neigh     [][]int   `json:"neigh"`
	// Mountain is 1 at a plate collision and fades with distance (the same
	// fade as tectonic uplift); clients use it to raise ridged ranges.
	Mountain []float64 `json:"mountain"`
	// Towns are the settlements, for client-side town generation.
	Towns []TerrainTown `json:"towns"`
	// CellKm is the mean cell spacing, so clients can scale detail noise.
	CellKm float64 `json:"cell_km"`
	// Rivers are polylines (lon, lat) traced down the drainage network.
	Rivers []River `json:"rivers"`
}

type TerrainTown struct {
	Lon        float64 `json:"lon"`
	Lat        float64 `json:"lat"`
	Population int64   `json:"pop"`
	Rank       int     `json:"rank"`
	Capital    bool    `json:"capital,omitempty"`
}

type River struct {
	Coords [][]float64 `json:"coords"`
	Flow   float64     `json:"flow"` // relative discharge at the mouth, 0..1
}

func round(v float64, d float64) float64 { return math.Round(v*d) / d }

// BuildTerrain extracts the render data from a simulated planet.
func BuildTerrain(p *Planet) *Terrain {
	g := p.Grid
	n := len(g.Cells)
	t := &Terrain{
		Biomes:    biomeNames,
		Lat:       make([]float64, n),
		Lon:       make([]float64, n),
		Height:    make([]float64, n),
		Biome:     make([]int, n),
		Neigh:     make([][]int, n),
		TempSea:   make([]float64, n),
		Rain:      make([]float64, n),
		Mountain:  make([]float64, n),
		LapseRate: p.Settings.LapseRate,
		CellKm:    math.Sqrt(p.CellAreaMean),
	}
	for i, c := range g.Cells {
		t.Lat[i] = round(c.Lat, 1e4)
		t.Lon[i] = round(c.Lon, 1e4)
		h := p.RawHeight[i] - p.SeaLevel
		if p.Land[i] {
			h = math.Max(h, 0.002) // keep land above the waterline
		} else {
			h = math.Min(h, -0.002)
		}
		t.Height[i] = round(h, 1e3)
		t.Biome[i] = int(p.Biome[i])
		t.Neigh[i] = c.Neigh
		t.TempSea[i] = round(p.TempC[i]+p.Settings.LapseRate*p.ElevKm[i], 1e2)
		t.Rain[i] = round(p.Rain[i], 1e3)
		if fade := p.Settings.UpliftFadeKm; fade > 0 && p.Land[i] {
			t.Mountain[i] = round(math.Exp(-p.DistToCollisionKm[i]/fade), 1e3)
		}
	}

	for _, st := range p.Settlements {
		c := g.Cells[st.Cell]
		t.Towns = append(t.Towns, TerrainTown{Lon: round(c.Lon, 1e5), Lat: round(c.Lat, 1e5), Population: st.Population, Rank: st.Rank})
	}

	// Rivers: start at river cells that no other river cell drains into and
	// follow Down until the water leaves the river network (sea or lake).
	feeds := make([]bool, n)
	for c := 0; c < n; c++ {
		if p.River[c] {
			if d := p.Down[c]; d >= 0 && p.River[d] {
				feeds[d] = true
			}
		}
	}
	maxFlow := 0.0
	for c := 0; c < n; c++ {
		if p.River[c] && p.Flow[c] > maxFlow {
			maxFlow = p.Flow[c]
		}
	}
	for c := 0; c < n; c++ {
		if !p.River[c] || feeds[c] {
			continue
		}
		var coords [][]float64
		cur, prevLon := c, g.Cells[c].Lon
		flow := 0.0
		for steps := 0; cur >= 0 && steps < n; steps++ {
			lon := g.Cells[cur].Lon
			for lon-prevLon > 180 {
				lon -= 360
			}
			for lon-prevLon < -180 {
				lon += 360
			}
			coords = append(coords, []float64{round(lon, 1e4), round(g.Cells[cur].Lat, 1e4)})
			prevLon = lon
			flow = p.Flow[cur]
			if !p.River[cur] {
				break // reached the sea or a lake: this point is the mouth
			}
			cur = p.Down[cur]
		}
		if len(coords) >= 2 && maxFlow > 0 {
			t.Rivers = append(t.Rivers, River{Coords: coords, Flow: round(math.Min(1, flow/maxFlow), 1e3)})
		}
	}
	return t
}
