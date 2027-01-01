package loto

import (
	"math"
	"math/rand/v2"
	"testing"
)

func history(n int) []Draw {
	rng := rand.New(rand.NewPCG(7, 7))
	out := make([]Draw, n)
	for i := range out {
		var m Mask
		for m.Count() < 15 {
			m |= 1 << rng.IntN(25)
		}
		out[i] = Draw{Number: i + 1, Mask: m}
	}
	return out
}

func TestGenerateRespectsRules(t *testing.T) {
	s := StateOf(history(500))
	r := DefaultRules()
	r.CycleTop, r.RepeatTop, r.Returning.On = "off", "off", false
	r.Fixed, r.Excluded = []int{1, 2}, []int{25}
	r.MaxCommon = 11
	res, err := Generate(&s, r, rand.New(rand.NewPCG(1, 2)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Games) != 10 || len(res.Conflicts) != 0 {
		t.Fatalf("jogos=%d conflitos=%v", len(res.Games), res.Conflicts)
	}
	for i, g := range res.Games {
		if g.Count() != 15 || !g.Has(1) || !g.Has(2) || g.Has(25) {
			t.Fatalf("jogo inválido: %v", g.Numbers())
		}
		if p := (g & s.Last).Count(); p < 8 || p > 10 {
			t.Fatalf("repetidos = %d", p)
		}
		for _, h := range res.Games[:i] {
			if (g & h).Count() > 11 {
				t.Fatal("jogos parecidos demais")
			}
		}
	}
}

func TestCoverageOfOneGame(t *testing.T) {
	p11, p12, _ := Coverage([]Mask{1<<15 - 1})
	if math.Abs(p11-10.59) > 0.01 || math.Abs(p12-1.82) > 0.01 {
		t.Fatalf("p11=%v p12=%v", p11, p12)
	}
}

func TestStateUsesStreaksAndCycle(t *testing.T) {
	var s State
	first := Mask(1<<15 - 1)
	s.Push(first)
	s.Push(first)
	if s.Streak[1] != 2 || s.Absence[25] != 2 || s.CycleTop().Count() != 10 {
		t.Fatalf("estado inesperado: %+v", s)
	}
	s.Push(All&^first | 0x1f)
	if s.Cycles != 1 || s.CycleTop() != 0 || s.Broken.Count() != 10 {
		t.Fatalf("ciclo inesperado: %+v", s)
	}
}
