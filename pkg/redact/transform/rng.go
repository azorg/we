// File: "rng.go"

package transform

import (
	"crypto/sha256"
	"encoding/binary"
)

// rng is a deterministic byte stream derived from a seed string. It is used
// only for format-preserving surrogate generation, never for secrets.
type rng struct {
	state   [32]byte
	counter uint64
	buf     [32]byte
	pos     int
}

func newRNG(seed string) *rng {
	r := &rng{pos: 32}
	r.state = sha256.Sum256([]byte(seed))
	return r
}

func (r *rng) nextByte() byte {
	if r.pos >= len(r.buf) {
		var in [40]byte
		copy(in[:32], r.state[:])
		binary.BigEndian.PutUint64(in[32:], r.counter)
		r.counter++
		r.buf = sha256.Sum256(in[:])
		r.pos = 0
	}
	b := r.buf[r.pos]
	r.pos++
	return b
}

// uint64 returns a deterministic unsigned integer.
func (r *rng) uint64() uint64 {
	var b [8]byte
	for i := range b {
		b[i] = r.nextByte()
	}
	return binary.BigEndian.Uint64(b[:])
}

// intn returns a deterministic value in [0, n).
func (r *rng) intn(n int) int {
	if n <= 1 {
		return 0
	}
	// #nosec G115 -- r.uint64() % uint64(n) is less than n <= MaxInt
	return int(r.uint64() % uint64(n))
}

func (r *rng) pickRune(set []rune, avoid rune) rune {
	if len(set) == 0 {
		return avoid
	}
	if len(set) == 1 {
		return set[0]
	}
	for i := 0; i < 8; i++ {
		c := set[r.intn(len(set))]
		if c != avoid {
			return c
		}
	}
	return set[r.intn(len(set))]
}

// EOF: "rng.go"
