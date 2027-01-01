package loto

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"sync"
)

type Chance struct {
	Label string  `json:"label"`
	Pct   float64 `json:"pct"`
}

// Coverage estima, sorteando concursos, a chance de pelo menos um dos jogos
// ser premiado e a de alcançar cada uma das primeiras faixas.
func Coverage(g *Game, games []Set, samples int) []Chance {
	levels := []int{}
	for _, t := range g.Tiers {
		if t > 0 && len(levels) < 3 {
			levels = append(levels, t)
		}
	}
	rng := rand.New(rand.NewPCG(2027, 1))
	var won int
	reached := make([]int, len(levels))
	for range samples {
		best, any := 0, false
		for range g.Sets {
			d := randomSet(rng, g.N, g.Drawn)
			for _, x := range games {
				h := x.Common(d)
				best = max(best, h)
				any = any || g.Pays(h)
			}
		}
		if any {
			won++
		}
		for i, l := range levels {
			if best >= l {
				reached[i]++
			}
		}
	}
	pct := func(n int) float64 { return 100 * float64(n) / float64(samples) }
	out := []Chance{{"ganhar algum prêmio", pct(won)}}
	for i, l := range levels {
		out = append(out, Chance{fmt.Sprintf("%d ou mais acertos", l), pct(reached[i])})
	}
	return out
}

type Backtest struct {
	Contests  int     `json:"contests"`
	Games     int     `json:"games"`
	WithPrize float64 `json:"withPrize"` // % de concursos com algum jogo premiado
	Hits      []int   `json:"hits"`      // jogos por quantidade de acertos
	Spent     float64 `json:"spent"`
	Won       float64 `json:"won"`
}

// RunBacktest aplica as regras nos últimos concursos, usando em cada um só o passado.
func RunBacktest(g *Game, draws []Draw, r Rules, last int) (Backtest, error) {
	out := Backtest{Hits: make([]int, g.Pick+1)}
	first := max(len(draws)-last, 10)
	if first >= len(draws) {
		return out, nil
	}
	empty := NewState(g)
	if _, err := Generate(g, &empty, r, rand.New(rand.NewPCG(1, 1))); err != nil {
		return out, err
	}
	states := make([]State, len(draws)-first)
	s := StateOf(g, draws[:first])
	for i, d := range draws[first:] {
		states[i] = s
		for _, set := range d.Sets {
			s.Push(set)
		}
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	var withPrize int
	var firstErr error
	workers := runtime.NumCPU()
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w; i < len(states); i += workers {
				d := draws[first+i]
				res, err := Generate(g, &states[i], r, rand.New(rand.NewPCG(2027, uint64(first+i))))
				mu.Lock()
				if err != nil {
					firstErr = err
				}
				won := false
				for _, x := range res.Games {
					hits, prize := g.Score(x, d)
					out.Hits[hits]++
					out.Games++
					out.Won += prize
					for _, set := range d.Sets {
						won = won || g.Pays(x.Common(set))
					}
				}
				out.Contests++
				if won {
					withPrize++
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	out.Spent = float64(out.Games) * g.Price
	out.WithPrize = 100 * float64(withPrize) / float64(out.Contests)
	return out, firstErr
}

type NumberStats struct {
	Number     int `json:"number"`
	Total      int `json:"total"`
	Streak     int `json:"streak"`
	Absence    int `json:"absence"`
	MaxStreak  int `json:"maxStreak"`
	MaxAbsence int `json:"maxAbsence"`
}

type Stats struct {
	Contests   int           `json:"contests"`
	Sorteios   int           `json:"sorteios"`
	Repeats    []int         `json:"repeats"`
	Numbers    []NumberStats `json:"numbers"`
	Last       []int         `json:"last"`
	CycleTop   []int         `json:"cycleTop"`
	CycleHist  [4][4]int     `json:"cycleHist"`
	RepeatTop  []int         `json:"repeatTop"`
	RepeatHist [4]int        `json:"repeatHist"`
	Returning  []int         `json:"returning"`
	Groups     [5][]int      `json:"groups"`
	Cycles     int           `json:"cycles"`
}

func Analyze(g *Game, draws []Draw) Stats {
	s := NewState(g)
	st := Stats{Contests: len(draws), Repeats: make([]int, g.Drawn+1), Numbers: make([]NumberStats, g.N)}
	for i := range st.Numbers {
		st.Numbers[i].Number = g.Min + i
	}
	for _, d := range draws {
		for _, set := range d.Sets {
			if s.Draws > 0 {
				st.Repeats[s.Last.Common(set)]++
			}
			s.Push(set)
			for n := range g.N {
				x := &st.Numbers[n]
				if set.Has(n) {
					x.Total++
				}
				x.Streak, x.Absence = s.Streak[n], s.Absence[n]
				x.MaxStreak = max(x.MaxStreak, x.Streak)
				x.MaxAbsence = max(x.MaxAbsence, x.Absence)
			}
		}
	}
	st.Sorteios, st.Cycles = s.Draws, s.Cycles
	st.Last, st.Returning = g.Numbers(s.Last), g.Numbers(s.Broken)
	st.CycleTop, st.CycleHist = g.Numbers(s.CycleTop()), s.CycleHist
	st.RepeatTop, st.RepeatHist = g.Numbers(s.RepeatTop()), s.RepeatHist
	for i, set := range s.Groups() {
		st.Groups[i] = g.Numbers(set)
	}
	return st
}
