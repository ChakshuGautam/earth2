package core

import (
	"math"
	"math/bits"
)

// mix64 is the SplitMix64 finaliser used for stateless hashing.
func mix64(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// hash3 hashes an integer lattice point and a seed to a uint64.
func hash3(seed uint64, x, y, z int64) uint64 {
	h := mix64(seed ^ uint64(x)*0x9E3779B97F4A7C15)
	h = mix64(h ^ (uint64(y)*0xC2B2AE3D27D4EB4F + 0x165667B19E3779F9))
	h = mix64(h ^ (uint64(z)*0x27D4EB2F165667C5 + 0x9E3779B97F4A7C15))
	return h
}

func fade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

// valueNoise3 returns smooth 3D value noise in [-1,1].
func valueNoise3(seed uint64, x, y, z float64) float64 {
	x0, y0, z0 := int64(math.Floor(x)), int64(math.Floor(y)), int64(math.Floor(z))
	fx, fy, fz := fade(x-float64(x0)), fade(y-float64(y0)), fade(z-float64(z0))
	unit := func(ix, iy, iz int64) float64 {
		return float64(hash3(seed, ix, iy, iz)>>11)/(1<<53)*2 - 1
	}
	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }
	c000 := unit(x0, y0, z0)
	c100 := unit(x0+1, y0, z0)
	c010 := unit(x0, y0+1, z0)
	c110 := unit(x0+1, y0+1, z0)
	c001 := unit(x0, y0, z0+1)
	c101 := unit(x0+1, y0, z0+1)
	c011 := unit(x0, y0+1, z0+1)
	c111 := unit(x0+1, y0+1, z0+1)
	x00 := lerp(c000, c100, fx)
	x10 := lerp(c010, c110, fx)
	x01 := lerp(c001, c101, fx)
	x11 := lerp(c011, c111, fx)
	y0v := lerp(x00, x10, fy)
	y1v := lerp(x01, x11, fy)
	return lerp(y0v, y1v, fz)
}

// fbm3 sums octaves of value noise on the unit sphere. The result is roughly
// in [-1,1].
func fbm3(seed uint64, p Vec3, freq float64, octaves int) float64 {
	sum, amp, norm := 0.0, 1.0, 0.0
	s := seed
	for o := 0; o < octaves; o++ {
		sum += amp * valueNoise3(s, p.X*freq+13.1*float64(o), p.Y*freq-7.7*float64(o), p.Z*freq+3.3*float64(o))
		norm += amp
		amp *= 0.5
		freq *= 2.03
		s = bits.RotateLeft64(s, 17) * 0x9E3779B97F4A7C15
	}
	return sum / norm
}
