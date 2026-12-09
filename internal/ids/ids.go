// Package ids mints and reads the ids a person or an agent types: a post's.
//
// The same as taskio's task ids: eight characters of Crockford's base32, lowercased, read off one
// screen and typed into another, or into a message to an agent.
package ids

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// Alphabet is Crockford's base32, lowercased. It leaves out i, l, o and u, so an id cannot be
// misread between glyphs that look alike or spell a word.
const Alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// Len is an id's length: 40 random bits, 32⁸ of them.
const Len = 8

// index maps a character to its value, with Crockford's substitutions folded in.
var index = func() map[byte]byte {
	m := make(map[byte]byte, 40)
	for i := 0; i < len(Alphabet); i++ {
		m[Alphabet[i]] = byte(i)
		m[Alphabet[i]-'a'+'A'] = byte(i)
	}
	// Read off one screen and typed into another, these are the ones that get confused.
	for _, sub := range [][2]byte{{'i', '1'}, {'l', '1'}, {'o', '0'}} {
		m[sub[0]] = m[sub[1]]
		m[sub[0]-'a'+'A'] = m[sub[1]]
	}
	return m
}()

// New mints an id. A clash is caught by the table's key and minted again by the caller; at any
// size this sees, the attempts expected are one.
func New() string {
	var b [5]byte
	rand.Read(b[:])
	n := uint64(b[0])<<32 | uint64(b[1])<<24 | uint64(b[2])<<16 | uint64(b[3])<<8 | uint64(b[4])
	out := make([]byte, Len)
	for i := Len - 1; i >= 0; i-- {
		out[i] = Alphabet[n&31]
		n >>= 5
	}
	return string(out)
}

// Normalize folds a typed id into its own form: case ignored, Crockford's substitutions made,
// and the hyphens and spaces an id copied out of prose brings with it dropped.
func Normalize(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '-' || c == ' ' || c == '\t' {
			continue
		}
		v, ok := index[c]
		if !ok {
			return "", fmt.Errorf("%q is not a post's id: %q is not one of its characters", s, string(c))
		}
		b.WriteByte(Alphabet[v])
	}
	if b.Len() != Len {
		return "", fmt.Errorf("%q is not a post's id: those are %d characters", s, Len)
	}
	return b.String(), nil
}
