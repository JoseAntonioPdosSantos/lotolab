// Package loto reúne as análises, o gerador de jogos e o teste no histórico.
package loto

import "sort"

// State é a situação antes do próximo sorteio. Os índices vão de 0 a N-1.
type State struct {
	N       int
	Draws   int
	Last    Set
	Streak  [100]int // sorteios seguidos saindo
	Absence [100]int // sorteios seguidos sem sair
	Seen    Set      // dezenas que já saíram no ciclo atual
	Broken  Set      // vinham de 2 ou mais seguidos e falharam no último
	Cycles  int

	// Quantas dezenas de cada topo saíram no sorteio seguinte.
	CycleHist  [4][4]int
	RepeatHist [4]int
}

func NewState(g *Game) State { return State{N: g.N} }

func (s *State) all() Set {
	var a Set
	for i := range s.N {
		a.Add(i)
	}
	return a
}

// CycleTop são as dezenas que faltam para fechar o ciclo.
func (s *State) CycleTop() Set {
	if s.Seen.Empty() {
		return Set{}
	}
	return s.all().Minus(s.Seen)
}

// RepeatTop são as 3 dezenas do último sorteio com a maior sequência.
func (s *State) RepeatTop() Set {
	idx := s.Last.Indexes()
	sort.SliceStable(idx, func(a, b int) bool { return s.Streak[idx[a]] > s.Streak[idx[b]] })
	var out Set
	for _, i := range idx[:min(3, len(idx))] {
		out.Add(i)
	}
	return out
}

// Groups separa as dezenas: 3+ seguidos, 2, 1, fora há 1 e fora há 2+.
func (s *State) Groups() [5]Set {
	var g [5]Set
	for n := range s.N {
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
		g[i].Add(n)
	}
	return g
}

// Push registra um sorteio e atualiza a situação.
func (s *State) Push(d Set) {
	if top := s.CycleTop(); top.Count() >= 1 && top.Count() <= 3 {
		s.CycleHist[top.Count()][top.Common(d)]++
	}
	if top := s.RepeatTop(); top.Count() == 3 {
		s.RepeatHist[top.Common(d)]++
	}
	s.Broken = Set{}
	for n := range s.N {
		if d.Has(n) {
			s.Streak[n]++
			s.Absence[n] = 0
			continue
		}
		if s.Streak[n] >= 2 {
			s.Broken.Add(n)
		}
		s.Streak[n] = 0
		s.Absence[n]++
	}
	s.Last = d
	s.Draws++
	s.Seen = s.Seen.Or(d)
	if s.Seen == s.all() {
		s.Seen = Set{}
		s.Cycles++
	}
}

func StateOf(g *Game, draws []Draw) State {
	s := NewState(g)
	for _, d := range draws {
		for _, set := range d.Sets {
			s.Push(set)
		}
	}
	return s
}
