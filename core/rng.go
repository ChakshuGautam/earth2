package core

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
)

// RNG is a small deterministic SplitMix64 generator. Every random choice in
// the generator is drawn from a named stream derived from the world seed, so
// the same seed and settings always produce identical output.
type RNG struct {
	s uint64
}

// NewRNG returns a generator seeded from sha256(seed, labels...).
func NewRNG(seed string, labels ...string) *RNG {
	h := sha256.Sum256([]byte(seed + "\x00" + strings.Join(labels, "\x00")))
	return &RNG{s: binary.LittleEndian.Uint64(h[:8])}
}

func (r *RNG) Uint64() uint64 {
	r.s += 0x9E3779B97F4A7C15
	z := r.s
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// Float64 returns a uniform value in [0,1).
func (r *RNG) Float64() float64 {
	return float64(r.Uint64()>>11) / (1 << 53)
}

// Intn returns a uniform integer in [0,n).
func (r *RNG) Intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.Uint64() % uint64(n))
}

// Norm returns an approximately standard normal value.
func (r *RNG) Norm() float64 {
	s := 0.0
	for i := 0; i < 6; i++ {
		s += r.Float64()
	}
	return (s - 3.0) * 1.4142135623730951
}

// Shuffle performs a deterministic Fisher-Yates shuffle on a copy of n ints.
func (r *RNG) Perm(n int) []int {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := r.Intn(i + 1)
		p[i], p[j] = p[j], p[i]
	}
	return p
}

// HashUint64 is a stateless deterministic hash for content-addressed choices
// (place names, surnames, IDs). It never depends on map iteration order.
func HashUint64(parts ...string) uint64 {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return binary.LittleEndian.Uint64(h[:8])
}

// HashFloat returns a deterministic float in [0,1) from string parts.
func HashFloat(parts ...string) float64 {
	return float64(HashUint64(parts...)>>11) / (1 << 53)
}

// HashIntn returns a deterministic integer in [0,n) from string parts.
func HashIntn(n int, parts ...string) int {
	if n <= 0 {
		return 0
	}
	return int(HashUint64(parts...) % uint64(n))
}

// base36 encodes a uint64 using lowercase base36 padded to width characters.
func base36(v uint64, width int) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	buf := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		buf[i] = digits[v%36]
		v /= 36
	}
	return string(buf)
}

// Base36ID returns a stable 5-char base36 id.
func Base36ID(seed, kind string, idx int) string {
	return base36(HashUint64(seed, kind+"-id", fmt.Sprintf("%d", idx)), 5)
}
