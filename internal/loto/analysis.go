package loto

import (
	"math/bits"
	"math/rand/v2"
	"runtime"
	"sync"
)

func trailing(m Mask) int { return bits.TrailingZeros32(uint32(m)) }

// Prize devolve o prêmio de um jogo com a quantidade de acertos informada.
func Prize(hits int, d Draw) float64 {
	switch hits {
	case 11:
		return 7
	case 12:
		return 14
	case 13:
		return 35
	case 14:
		return d.Prize14
	case 15:
		return d.Prize15
	}
	return 0
}

const BetPrice = 3.5

// Coverage calcula, sobre todas as 3.268.760 combinações, a chance de pelo
// menos um dos jogos fazer 11, 12 e 13 acertos ou mais.
func Coverage(games []Mask) (p11, p12, p13 float64) {
	var total, c11, c12, c13 int
	for c := uint32(1<<15 - 1); c < 1<<25; {
		best := 0
		for _, g := range games {
			best = max(best, bits.OnesCount32(c&uint32(g)))
		}
		total++
		if best >= 11 {
			c11++
		}
		if best >= 12 {
			c12++
		}
		if best >= 13 {
			c13++
		}
		low := c & -c
		next := c + low
		c = (next^c)/low>>2 | next
	}
	f := func(n int) float64 { return 100 * float64(n) / float64(total) }
	return f(c11), f(c12), f(c13)
}

type Backtest struct {
	Contests int     `json:"contests"`
	Games    int     `json:"games"`
	With11   float64 `json:"with11"`
	With12   float64 `json:"with12"`
	Hits     [16]int `json:"hits"`
	Spent    float64 `json:"spent"`
	Won      float64 `json:"won"`
}

// RunBacktest aplica as regras nos últimos concursos, usando em cada um só o passado.
func RunBacktest(draws []Draw, r Rules, last int) (Backtest, error) {
	var out Backtest
	first := max(len(draws)-last, 10)
	if first >= len(draws) {
		return out, nil
	}
	if _, err := Generate(&State{}, r, rand.New(rand.NewPCG(1, 1))); err != nil {
		return out, err
	}
	states := make([]State, len(draws))
	var s State
	for i, d := range draws {
		states[i] = s
		s.Push(d.Mask)
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	var with11, with12 int
	var firstErr error
	workers := runtime.NumCPU()
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := first + w; i < len(draws); i += workers {
				res, err := Generate(&states[i], r, rand.New(rand.NewPCG(2027, uint64(i))))
				mu.Lock()
				if err != nil {
					firstErr = err
				}
				best := 0
				for _, g := range res.Games {
					h := (g & draws[i].Mask).Count()
					best = max(best, h)
					out.Hits[h]++
					out.Games++
					out.Won += Prize(h, draws[i])
				}
				out.Contests++
				if best >= 11 {
					with11++
				}
				if best >= 12 {
					with12++
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	out.Spent = float64(out.Games) * BetPrice
	out.With11 = 100 * float64(with11) / float64(out.Contests)
	out.With12 = 100 * float64(with12) / float64(out.Contests)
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
	Repeats    [16]int       `json:"repeats"`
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

func Analyze(draws []Draw) Stats {
	var s State
	st := Stats{Contests: len(draws), Numbers: make([]NumberStats, 25)}
	for i := range st.Numbers {
		st.Numbers[i].Number = i + 1
	}
	for i, d := range draws {
		if i > 0 {
			st.Repeats[(s.Last&d.Mask).Count()]++
		}
		s.Push(d.Mask)
		for n := 1; n <= 25; n++ {
			x := &st.Numbers[n-1]
			if d.Mask.Has(n) {
				x.Total++
			}
			x.Streak, x.Absence = s.Streak[n], s.Absence[n]
			x.MaxStreak = max(x.MaxStreak, x.Streak)
			x.MaxAbsence = max(x.MaxAbsence, x.Absence)
		}
	}
	st.Last, st.Returning, st.Cycles = s.Last.Numbers(), s.Broken.Numbers(), s.Cycles
	st.CycleTop, st.CycleHist = s.CycleTop().Numbers(), s.CycleHist
	st.RepeatTop, st.RepeatHist = s.RepeatTop().Numbers(), s.RepeatHist
	for i, g := range s.Groups() {
		st.Groups[i] = g.Numbers()
	}
	return st
}
