// Package loto reúne as análises, o gerador de jogos e o teste no histórico.
package loto

import (
	"math/bits"
	"sort"
)

// Mask representa um conjunto de dezenas: o bit 0 é a dezena 1.
type Mask uint32

const All Mask = 1<<25 - 1

type Draw struct {
	Number  int
	Date    string
	Mask    Mask
	Prize14 float64
	Prize15 float64
}

func NewMask(nums []int) Mask {
	var m Mask
	for _, n := range nums {
		if n >= 1 && n <= 25 {
			m |= 1 << (n - 1)
		}
	}
	return m
}

func (m Mask) Has(n int) bool { return m&(1<<(n-1)) != 0 }
func (m Mask) Count() int     { return bits.OnesCount32(uint32(m)) }

func (m Mask) Numbers() []int {
	out := []int{}
	for n := 1; n <= 25; n++ {
		if m.Has(n) {
			out = append(out, n)
		}
	}
	return out
}

// State é a situação antes do próximo concurso. É um valor: pode ser copiado.
type State struct {
	Draws   int
	Last    Mask
	Streak  [26]int // concursos seguidos saindo
	Absence [26]int // concursos seguidos sem sair
	Seen    Mask    // dezenas que já saíram no ciclo atual
	Broken  Mask    // vinham de 2 ou mais seguidos e falharam no último
	Cycles  int

	// Quantas dezenas de cada topo saíram no concurso seguinte, por tamanho do topo.
	CycleHist  [4][4]int
	RepeatHist [4]int
}

// CycleTop são as dezenas que faltam para fechar o ciclo.
func (s *State) CycleTop() Mask {
	if s.Seen == 0 {
		return 0
	}
	return All &^ s.Seen
}

// RepeatTop são as 3 dezenas com a maior sequência atual.
func (s *State) RepeatTop() Mask {
	nums := s.Last.Numbers()
	sort.SliceStable(nums, func(a, b int) bool { return s.Streak[nums[a]] > s.Streak[nums[b]] })
	if len(nums) > 3 {
		nums = nums[:3]
	}
	return NewMask(nums)
}

// Groups separa as dezenas pela situação: 3+ seguidos, 2, 1, fora há 1 e fora há 2+.
func (s *State) Groups() [5]Mask {
	var g [5]Mask
	for n := 1; n <= 25; n++ {
		var i int
		switch {
		case s.Streak[n] >= 3:
			i = 0
		case s.Streak[n] == 2:
			i = 1
		case s.Streak[n] == 1:
			i = 2
		case s.Absence[n] == 1:
			i = 3
		default:
			i = 4
		}
		g[i] |= 1 << (n - 1)
	}
	return g
}

// Push registra um concurso e atualiza a situação.
func (s *State) Push(d Mask) {
	if top := s.CycleTop(); top.Count() >= 1 && top.Count() <= 3 {
		s.CycleHist[top.Count()][(top&d).Count()]++
	}
	if top := s.RepeatTop(); top.Count() == 3 {
		s.RepeatHist[(top&d).Count()]++
	}
	s.Broken = 0
	for n := 1; n <= 25; n++ {
		if d.Has(n) {
			s.Streak[n]++
			s.Absence[n] = 0
			continue
		}
		if s.Streak[n] >= 2 {
			s.Broken |= 1 << (n - 1)
		}
		s.Streak[n] = 0
		s.Absence[n]++
	}
	s.Last = d
	s.Draws++
	s.Seen |= d
	if s.Seen == All {
		s.Seen = 0
		s.Cycles++
	}
}

func StateOf(draws []Draw) State {
	var s State
	for _, d := range draws {
		s.Push(d.Mask)
	}
	return s
}
