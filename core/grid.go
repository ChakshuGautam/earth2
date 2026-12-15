package core

import (
	"fmt"
	"math"
	"sort"
)

// EarthRadiusKm is the nominal radius of Earth-2, equal to Earth's mean radius
// so that travel costs, settlement spacing and climate use familiar units.
const EarthRadiusKm = 6371.0

// Vec3 is a point or direction in 3D. Cell centres are unit vectors.
type Vec3 struct{ X, Y, Z float64 }

func (v Vec3) Add(o Vec3) Vec3      { return Vec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }
func (v Vec3) Sub(o Vec3) Vec3      { return Vec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }
func (v Vec3) Scale(s float64) Vec3 { return Vec3{v.X * s, v.Y * s, v.Z * s} }
func (v Vec3) Dot(o Vec3) float64   { return v.X*o.X + v.Y*o.Y + v.Z*o.Z }
func (v Vec3) Cross(o Vec3) Vec3 {
	return Vec3{v.Y*o.Z - v.Z*o.Y, v.Z*o.X - v.X*o.Z, v.X*o.Y - v.Y*o.X}
}
func (v Vec3) Len() float64 { return math.Sqrt(v.Dot(v)) }
func (v Vec3) Norm() Vec3 {
	l := v.Len()
	if l == 0 {
		return v
	}
	return v.Scale(1 / l)
}

// LatLonToVec converts degrees to a unit vector. Longitude 0 lies on +X and
// longitude 90E on +Z, latitude on +Y.
func LatLonToVec(lat, lon float64) Vec3 {
	la := lat * math.Pi / 180
	lo := lon * math.Pi / 180
	cl := math.Cos(la)
	return Vec3{cl * math.Cos(lo), math.Sin(la), cl * math.Sin(lo)}
}

// VecToLatLon converts a unit vector to latitude and longitude in degrees.
func VecToLatLon(v Vec3) (lat, lon float64) {
	v = v.Norm()
	lat = math.Asin(math.Max(-1, math.Min(1, v.Y))) * 180 / math.Pi
	lon = math.Atan2(v.Z, v.X) * 180 / math.Pi
	return
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Cell is one Voronoi cell of the icosahedral geodesic grid: the spherical
// Voronoi region around one evenly-spread point. Cells are hexagons except
// for twelve pentagons.
type Cell struct {
	ID      int
	Pos     Vec3
	Lat     float64      // degrees
	Lon     float64      // degrees
	Neigh   []int        // neighbours, ascending by ID
	Corners [][2]float64 // [lon, lat] pairs, counter-clockwise seen from outside
	AreaKm2 float64
}

// Grid is the equal-area-ish cell graph on the sphere. Building it for
// frequency n gives 10n^2+2 cells and 20n^2 triangles.
type Grid struct {
	N         int
	Cells     []Cell
	Triangles [][3]int
}

// BuildGrid builds the icosahedral geodesic grid with the given frequency.
// The cells are the spherical Voronoi regions of the grid points.
func BuildGrid(n int) (*Grid, error) {
	if n < 1 {
		return nil, fmt.Errorf("grid frequency must be >= 1, got %d", n)
	}
	verts, faces := icosahedron()

	// Subdivide each face and deduplicate shared vertices. Coordinates are
	// built in canonical (vertex-index sorted) order so shared edge points are
	// bit-identical regardless of which face produced them.
	index := map[Vec3]int{}
	var pos []Vec3
	lookup := func(terms [][2]int) int {
		// terms: (vertexIndex, weight); canonical order by vertex index.
		sort.Slice(terms, func(i, j int) bool { return terms[i][0] < terms[j][0] })
		var acc Vec3
		for _, t := range terms {
			w := float64(t[1])
			v := verts[t[0]]
			acc = acc.Add(v.Scale(w))
		}
		p := acc.Norm()
		if id, ok := index[p]; ok {
			return id
		}
		id := len(pos)
		pos = append(pos, p)
		index[p] = id
		return id
	}

	var tris [][3]int
	for _, f := range faces {
		a, b, c := f[0], f[1], f[2]
		for i := 0; i <= n; i++ {
			for j := 0; j <= n-i; j++ {
				k := n - i - j
				// Cache the three barycentric corners of this lattice point.
				// Only needed to construct triangles below.
				_ = k
			}
		}
		pt := func(i, j int) int {
			k := n - i - j
			return lookup([][2]int{{a, i}, {b, j}, {c, k}})
		}
		for i := 0; i < n; i++ {
			for j := 0; j < n-i; j++ {
				k := n - i - j
				v1 := pt(i, j)
				v2 := pt(i+1, j)
				v3 := pt(i, j+1)
				tris = append(tris, [3]int{v1, v2, v3})
				if k > 1 {
					v4 := pt(i+1, j+1)
					tris = append(tris, [3]int{v2, v4, v3})
				}
			}
		}
	}

	numCells := len(pos)
	cells := make([]Cell, numCells)
	neighSets := make([]map[int]struct{}, numCells)
	incident := make([][]int, numCells)
	for i := range neighSets {
		neighSets[i] = map[int]struct{}{}
	}
	for ti, t := range tris {
		// Orient every triangle outward.
		a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
		if a.Sub(b).Cross(a.Sub(c)).Dot(a) < 0 {
			t[1], t[2] = t[2], t[1]
			tris[ti] = t
		}
		for k := 0; k < 3; k++ {
			u, v := t[k], t[(k+1)%3]
			neighSets[u][v] = struct{}{}
			neighSets[v][u] = struct{}{}
			incident[t[k]] = append(incident[t[k]], ti)
		}
	}
	for i := range incident {
		sort.Ints(incident[i])
	}

	triCentroid := make([]Vec3, len(tris))
	for ti, t := range tris {
		triCentroid[ti] = pos[t[0]].Add(pos[t[1]]).Add(pos[t[2]]).Norm()
	}

	for i := 0; i < numCells; i++ {
		lat, lon := VecToLatLon(pos[i])
		cells[i] = Cell{ID: i, Pos: pos[i], Lat: lat, Lon: lon}
		nb := make([]int, 0, len(neighSets[i]))
		for v := range neighSets[i] {
			nb = append(nb, v)
		}
		sort.Ints(nb)
		cells[i].Neigh = nb
		cells[i].Corners = cellCorners(pos[i], incident[i], triCentroid)
		cells[i].AreaKm2 = sphericalPolygonArea(pos[i], cells[i].Corners)
	}
	return &Grid{N: n, Cells: cells, Triangles: tris}, nil
}

// cellCorners returns the Voronoi polygon around v as [lon,lat] corners in
// counter-clockwise order when seen from outside the sphere.
func cellCorners(v Vec3, incident []int, centroids []Vec3) [][2]float64 {
	// Tangent basis (e1, e2, v) right-handed so that atan2 sorts CCW.
	var e1 Vec3
	if math.Abs(v.Z) < 0.9 {
		e1 = v.Cross(Vec3{0, 0, 1}).Norm()
	} else {
		e1 = v.Cross(Vec3{1, 0, 0}).Norm()
	}
	e2 := v.Cross(e1)
	type ang struct {
		a   float64
		idx int
	}
	angs := make([]ang, len(incident))
	for k, ti := range incident {
		c := centroids[ti]
		angs[k] = ang{math.Atan2(c.Dot(e2), c.Dot(e1)), ti}
	}
	sort.Slice(angs, func(i, j int) bool {
		if angs[i].a == angs[j].a {
			return angs[i].idx < angs[j].idx
		}
		return angs[i].a < angs[j].a
	})
	out := make([][2]float64, len(angs))
	for k, a := range angs {
		lat, lon := VecToLatLon(centroids[a.idx])
		out[k] = [2]float64{lon, lat}
	}
	return out
}

// sphericalPolygonArea returns the area in km^2 of the spherical polygon whose
// first vertex is v and whose remaining corners (lon,lat) are CCW.
func sphericalPolygonArea(v Vec3, corners [][2]float64) float64 {
	total := 0.0
	for i := 0; i < len(corners); i++ {
		a := LatLonToVec(corners[i][1], corners[i][0])
		b := LatLonToVec(corners[(i+1)%len(corners)][1], corners[(i+1)%len(corners)][0])
		total += sphericalTriangleArea(v, a, b)
	}
	return total * EarthRadiusKm * EarthRadiusKm
}

// sphericalTriangleArea uses the Van Oosterom-Strackee formula.
func sphericalTriangleArea(a, b, c Vec3) float64 {
	num := math.Abs(a.Dot(b.Cross(c)))
	den := 1 + a.Dot(b) + b.Dot(c) + c.Dot(a)
	return 2 * math.Atan2(num, den)
}

// icosahedron returns the 12 unit vertices and the 20 outward-facing faces.
func icosahedron() ([]Vec3, [][3]int) {
	phi := (1 + math.Sqrt(5)) / 2
	raw := [][3]float64{
		{0, 1, phi}, {0, -1, phi}, {0, 1, -phi}, {0, -1, -phi},
		{1, phi, 0}, {-1, phi, 0}, {1, -phi, 0}, {-1, -phi, 0},
		{phi, 0, 1}, {phi, 0, -1}, {-phi, 0, 1}, {-phi, 0, -1},
	}
	verts := make([]Vec3, len(raw))
	for i, r := range raw {
		verts[i] = Vec3{r[0], r[1], r[2]}.Norm()
	}
	var faces [][3]int
	eps := 1e-9
	for i := 0; i < 12; i++ {
		for j := i + 1; j < 12; j++ {
			for k := j + 1; k < 12; k++ {
				n := verts[j].Sub(verts[i]).Cross(verts[k].Sub(verts[i]))
				if n.Len() < eps {
					continue
				}
				n = n.Norm()
				side := n.Dot(verts[i])
				if math.Abs(side) < eps {
					continue // coplanar through origin, cannot be a face
				}
				if side < 0 {
					n = n.Scale(-1)
					side = -side
				}
				ok := true
				for m := 0; m < 12; m++ {
					if m == i || m == j || m == k {
						continue
					}
					if n.Dot(verts[m]) >= side-eps {
						ok = false
						break
					}
				}
				if ok {
					f := [3]int{i, j, k}
					// Ensure counter-clockwise orientation seen from outside.
					nn := verts[f[1]].Sub(verts[f[0]]).Cross(verts[f[2]].Sub(verts[f[0]]))
					if nn.Dot(verts[f[0]]) < 0 {
						f[1], f[2] = f[2], f[1]
					}
					faces = append(faces, f)
				}
			}
		}
	}
	return verts, faces
}

// DistKm is the great-circle distance between two cell centres in km.
func (g *Grid) DistKm(a, b int) float64 {
	ca, cb := g.Cells[a], g.Cells[b]
	lat1, lon1 := ca.Lat*math.Pi/180, ca.Lon*math.Pi/180
	lat2, lon2 := cb.Lat*math.Pi/180, cb.Lon*math.Pi/180
	dlat := lat2 - lat1
	dlon := lon2 - lon1
	h := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(lat1)*math.Cos(lat2)*math.Sin(dlon/2)*math.Sin(dlon/2)
	return 2 * EarthRadiusKm * math.Asin(math.Min(1, math.Sqrt(h)))
}

// AngleKm is the great-circle angle distance between two unit vectors, in km.
func AngleKm(a, b Vec3) float64 {
	return EarthRadiusKm * math.Acos(clamp(a.Dot(b), -1, 1))
}

// FrequencyForCells returns the smallest grid frequency whose cell count is at
// least the requested number of cells.
func FrequencyForCells(n int) int {
	if n <= 0 {
		return 1
	}
	f := int(math.Sqrt(float64(n-2)/10.0)) + 1
	for 10*f*f+2 < n {
		f++
	}
	for f > 1 && 10*(f-1)*(f-1)+2 >= n {
		f--
	}
	return f
}

// GridCells returns the number of cells for frequency n.
func GridCells(n int) int { return 10*n*n + 2 }
