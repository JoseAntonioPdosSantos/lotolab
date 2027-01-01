package loto

import "math/bits"

// Set é um conjunto de índices de 0 a 99. O índice i é a dezena Game.Min+i.
type Set [2]uint64

func (s *Set) Add(i int)    { s[i>>6] |= 1 << (i & 63) }
func (s *Set) Remove(i int) { s[i>>6] &^= 1 << (i & 63) }
func (s Set) Has(i int) bool {
	return s[i>>6]&(1<<(i&63)) != 0
}
func (s Set) Count() int       { return bits.OnesCount64(s[0]) + bits.OnesCount64(s[1]) }
func (s Set) And(o Set) Set    { return Set{s[0] & o[0], s[1] & o[1]} }
func (s Set) Or(o Set) Set     { return Set{s[0] | o[0], s[1] | o[1]} }
func (s Set) Minus(o Set) Set  { return Set{s[0] &^ o[0], s[1] &^ o[1]} }
func (s Set) Common(o Set) int { return s.And(o).Count() }
func (s Set) Empty() bool      { return s[0]|s[1] == 0 }

// Indexes devolve os índices presentes, em ordem crescente.
func (s Set) Indexes() []int {
	out := []int{}
	for w, word := range s {
		for ; word != 0; word &= word - 1 {
			out = append(out, w*64+bits.TrailingZeros64(word))
		}
	}
	return out
}
