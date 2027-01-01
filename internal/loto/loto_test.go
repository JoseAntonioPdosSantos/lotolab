package loto

import (
	"math"
	"math/rand/v2"
	"testing"
)

func history(g *Game, n int) []Draw {
	rng := rand.New(rand.NewPCG(7, 7))
	out := make([]Draw, n)
	for i := range out {
		out[i] = Draw{Number: i + 1}
		for range g.Sets {
			out[i].Sets = append(out[i].Sets, randomSet(rng, g.N, g.Drawn))
		}
	}
	return out
}

func TestEveryGameGeneratesValidBets(t *testing.T) {
	for _, g := range Games {
		draws := history(g, 300)
		s := StateOf(g, draws)
		r := DefaultRules(g)
		res, err := Generate(g, &s, r, rand.New(rand.NewPCG(1, 2)))
		if err != nil || len(res.Games) != r.Games {
			t.Fatalf("%s: jogos=%d erro=%v", g.ID, len(res.Games), err)
		}
		for _, x := range res.Games {
			if x.Count() != g.Pick || !g.Valid(g.Numbers(x), g.Pick) {
				t.Fatalf("%s: jogo inválido %v", g.ID, g.Numbers(x))
			}
		}
		b, err := RunBacktest(g, draws, r, 20)
		if err != nil || b.Contests != 20 || b.Games != 200 {
			t.Fatalf("%s: teste %+v %v", g.ID, b, err)
		}
		Analyze(g, draws)
	}
}

func TestFixedAndExcluded(t *testing.T) {
	g := Games[0]
	s := StateOf(g, history(g, 500))
	r := DefaultRules(g)
	r.CycleTop, r.RepeatTop, r.Returning.On = "off", "off", false
	r.Fixed, r.Excluded, r.MaxCommon = []int{1, 2}, []int{25}, 11
	res, err := Generate(g, &s, r, rand.New(rand.NewPCG(1, 2)))
	if err != nil || len(res.Conflicts) != 0 {
		t.Fatalf("%v %v", res.Conflicts, err)
	}
	for _, x := range res.Games {
		if !x.Has(0) || !x.Has(1) || x.Has(24) {
			t.Fatalf("jogo inválido: %v", g.Numbers(x))
		}
		if p := x.Common(s.Last); p < 8 || p > 10 {
			t.Fatalf("repetidos = %d", p)
		}
	}
}

func TestCoverageOfOneLotofacilGame(t *testing.T) {
	g := Games[0]
	c := Coverage(g, []Set{randomSet(rand.New(rand.NewPCG(3, 3)), 25, 15)}, 500_000)
	if math.Abs(c[0].Pct-10.59) > 0.2 || math.Abs(c[2].Pct-1.82) > 0.1 {
		t.Fatalf("%+v", c)
	}
}

func TestScore(t *testing.T) {
	dupla, _ := Find("duplasena")
	game := dupla.Set([]int{1, 2, 3, 4, 5, 6})
	d := Draw{Sets: []Set{dupla.Set([]int{1, 2, 3, 40, 41, 42}), dupla.Set([]int{1, 2, 3, 4, 41, 42})},
		Prizes: []map[int]float64{{3: 3}, {4: 100}}}
	if hits, prize := dupla.Score(game, d); hits != 4 || prize != 103 {
		t.Fatalf("dupla: %d %v", hits, prize)
	}
	mania, _ := Find("lotomania")
	var fifty, twenty []int
	for i := range 50 {
		fifty = append(fifty, i)
	}
	for i := 50; i < 70; i++ {
		twenty = append(twenty, i)
	}
	d = Draw{Sets: []Set{mania.Set(twenty)}, Prizes: []map[int]float64{{0: 500}}}
	if hits, prize := mania.Score(mania.Set(fifty), d); hits != 0 || prize != 500 {
		t.Fatalf("lotomania: %d %v", hits, prize)
	}
}

func TestStateUsesStreaksAndCycle(t *testing.T) {
	g := Games[0]
	s := NewState(g)
	var first []int
	for i := 1; i <= 15; i++ {
		first = append(first, i)
	}
	s.Push(g.Set(first))
	s.Push(g.Set(first))
	if s.Streak[0] != 2 || s.Absence[24] != 2 || s.CycleTop().Count() != 10 {
		t.Fatalf("estado inesperado: %+v", s)
	}
	s.Push(g.Set([]int{1, 2, 3, 4, 5, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25}))
	if s.Cycles != 1 || !s.CycleTop().Empty() || s.Broken.Count() != 10 {
		t.Fatalf("ciclo inesperado: %+v", s)
	}
}
