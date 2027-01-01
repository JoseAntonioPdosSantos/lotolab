package loto

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"
)

type Range struct {
	On  bool `json:"on"`
	Min int  `json:"min"`
	Max int  `json:"max"`
}

// Rules são os critérios de geração. CycleTop e RepeatTop aceitam
// "off", "mix" (proporção do histórico) ou uma quantidade fixa.
type Rules struct {
	Games     int    `json:"games"`
	CycleTop  string `json:"cycleTop"`
	RepeatTop string `json:"repeatTop"`
	Returning Range  `json:"returning"`
	Previous  Range  `json:"previous"`
	Odd       Range  `json:"odd"`
	Sum       Range  `json:"sum"`
	MaxCommon int    `json:"maxCommon"` // 0 desliga
	GroupsOn  bool   `json:"groupsOn"`
	Groups    [5]int `json:"groups"`
	Fixed     []int  `json:"fixed"`
	Excluded  []int  `json:"excluded"`
}

const MaxGames = 50

// DefaultRules sugere os critérios de cada modalidade.
func DefaultRules(g *Game) Rules {
	r := Rules{Games: 10, CycleTop: "mix", RepeatTop: "mix", Groups: [5]int{3, 3, 3, 3, 3}}
	if g.ID == "lotofacil" {
		r.Returning = Range{true, 3, 4}
		r.Previous = Range{true, 8, 10}
		r.Odd = Range{true, 6, 9}
		r.Sum = Range{true, 175, 215}
		r.MaxCommon = 9
		return r
	}
	// Faixas onde caem cerca de 80% dos jogos feitos ao acaso.
	rng := rand.New(rand.NewPCG(1, 2))
	var previous, odds, sums []int
	last := randomSet(rng, g.N, g.Drawn)
	for range 4000 {
		var o, t, c int
		for _, i := range randomSet(rng, g.N, g.Pick).Indexes() {
			n := i + g.Min
			o += n % 2
			t += n
			if last.Has(i) {
				c++
			}
		}
		previous, odds, sums = append(previous, c), append(odds, o), append(sums, t)
	}
	band := func(v []int) Range {
		sort.Ints(v)
		return Range{true, v[len(v)/10], v[len(v)*9/10]}
	}
	r.Previous, r.Odd, r.Sum = band(previous), band(odds), band(sums)
	r.Returning = Range{false, 0, 1}
	r.MaxCommon = (g.Pick*g.Pick+g.N-1)/g.N + 1
	return r
}

func randomSet(rng *rand.Rand, n, k int) Set {
	var pool [100]int
	for i := range n {
		pool[i] = i
	}
	var s Set
	for i := range k {
		j := i + rng.IntN(n-i)
		pool[i], pool[j] = pool[j], pool[i]
		s.Add(pool[i])
	}
	return s
}

type rule struct {
	name     string
	set      Set
	sum      bool
	min, max int
}

func (r rule) miss(g Set, base int) int {
	var v int
	if r.sum {
		for _, i := range g.Indexes() {
			v += i + base
		}
	} else {
		v = g.Common(r.set)
	}
	d := max(r.min-v, v-r.max, 0)
	if r.sum {
		return (d + 9) / 10
	}
	return d
}

type Result struct {
	Games     []Set
	Conflicts []string // regras que não couberam em algum jogo
}

// plan distribui, entre os jogos, quantas dezenas do topo cada um leva.
func plan(mode string, hist []int, games int, rng *rand.Rand) ([]int, error) {
	if mode == "" || mode == "off" {
		return nil, nil
	}
	out := make([]int, 0, games)
	if mode != "mix" {
		v, err := strconv.Atoi(mode)
		if err != nil || v < 0 || v >= len(hist) {
			return nil, errors.New("quantidade inválida para o topo")
		}
		for range games {
			out = append(out, v)
		}
		return out, nil
	}
	total := 0
	for _, h := range hist {
		total += h
	}
	if total == 0 {
		return nil, nil
	}
	type rest struct{ value, frac int }
	rests := []rest{}
	for v, h := range hist {
		for range h * games / total {
			out = append(out, v)
		}
		rests = append(rests, rest{v, h * games % total})
	}
	sort.SliceStable(rests, func(a, b int) bool { return rests[a].frac > rests[b].frac })
	for i := 0; len(out) < games; i++ {
		out = append(out, rests[i].value)
	}
	rng.Shuffle(len(out), func(a, b int) { out[a], out[b] = out[b], out[a] })
	return out, nil
}

// Generate cria os jogos. Como cada jogo depende dos anteriores, quando alguma
// regra não cabe ele recomeça algumas vezes antes de avisar do conflito.
func Generate(g *Game, s *State, r Rules, rng *rand.Rand) (res Result, err error) {
	for try := range 6 {
		next, err := attempt(g, s, r, rng)
		if err != nil {
			return next, err
		}
		if try == 0 || len(next.Conflicts) < len(res.Conflicts) {
			res = next
		}
		if len(res.Conflicts) == 0 {
			break
		}
	}
	return res, nil
}

// attempt busca, por trocas de dezenas, jogos que cumpram as regras.
func attempt(g *Game, s *State, r Rules, rng *rand.Rand) (Result, error) {
	var res Result
	if r.Games < 1 || r.Games > MaxGames {
		return res, errors.New("quantidade de jogos deve ser de 1 a 50")
	}
	fixed, excluded := g.Set(r.Fixed), g.Set(r.Excluded)
	if fixed.Count() > g.Pick || excluded.Count() > g.N-g.Pick || fixed.Common(excluded) != 0 {
		return res, fmt.Errorf("marque no máximo %d dezenas fixas e %d excluídas, sem repetir", g.Pick, g.N-g.Pick)
	}
	var odd Set
	for i := range g.N {
		if (i+g.Min)%2 == 1 {
			odd.Add(i)
		}
	}

	var cyclePlan, repeatPlan []int
	var err error
	cycle, repeat := s.CycleTop(), s.RepeatTop()
	if n := cycle.Count(); n >= 1 && n <= 3 {
		if cyclePlan, err = plan(r.CycleTop, s.CycleHist[n][:n+1], r.Games, rng); err != nil {
			return res, err
		}
	}
	if repeat.Count() == 3 {
		if repeatPlan, err = plan(r.RepeatTop, s.RepeatHist[:], r.Games, rng); err != nil {
			return res, err
		}
	}

	base := []rule{}
	add := func(name string, set Set, x Range) {
		if x.On {
			base = append(base, rule{name: name, set: set, min: x.Min, max: x.Max})
		}
	}
	returning := r.Returning
	returning.Min = min(returning.Min, s.Broken.Count())
	add("voltam", s.Broken, returning)
	add("repetidos do anterior", s.Last, r.Previous)
	add("ímpares", odd, r.Odd)
	if r.Sum.On {
		base = append(base, rule{name: "soma", sum: true, min: r.Sum.Min, max: r.Sum.Max})
	}
	if r.GroupsOn {
		names := [5]string{"3+ seguidos", "2 seguidos", "1 seguido", "fora há 1", "fora há 2+"}
		for i, set := range s.Groups() {
			q := min(r.Groups[i], set.Count())
			add("grupo "+names[i], set, Range{true, q, q})
		}
	}

	conflicts := map[string]bool{}
	for k := range r.Games {
		rules := slices.Clone(base)
		if cyclePlan != nil {
			rules = append(rules, rule{name: "topo do ciclo", set: cycle, min: cyclePlan[k], max: cyclePlan[k]})
		}
		if repeatPlan != nil {
			rules = append(rules, rule{name: "topo dos repetidos", set: repeat, min: repeatPlan[k], max: repeatPlan[k]})
		}
		if r.MaxCommon > 0 {
			for _, h := range res.Games {
				rules = append(rules, rule{name: "diferença entre jogos", set: h, max: r.MaxCommon})
			}
		}
		game, ok := search(g, rules, fixed, excluded, res.Games, rng)
		if !ok {
			break
		}
		for _, x := range rules {
			if x.miss(game, g.Min) > 0 {
				conflicts[x.name] = true
			}
		}
		res.Games = append(res.Games, game)
	}
	for name := range conflicts {
		res.Conflicts = append(res.Conflicts, name)
	}
	sort.Strings(res.Conflicts)
	return res, nil
}

func search(g *Game, rules []rule, fixed, excluded Set, done []Set, rng *rand.Rand) (Set, bool) {
	penalty := func(x Set) (p int) {
		for _, r := range rules {
			p += r.miss(x, g.Min)
		}
		return
	}
	pool := g.All().Minus(fixed).Minus(excluded).Indexes()
	need := g.Pick - fixed.Count()

	var best Set
	score, found := int(^uint(0)>>1), 0
	for try := 0; try < 60 && found < 8; try++ {
		rng.Shuffle(len(pool), func(a, b int) { pool[a], pool[b] = pool[b], pool[a] })
		x := fixed
		for _, i := range pool[:need] {
			x.Add(i)
		}
		// pool[:need] está no jogo e pool[need:] está fora.
		p := penalty(x)
		for i := 0; i < 900 && p > 0 && need > 0 && need < len(pool); i++ {
			a, b := rng.IntN(need), need+rng.IntN(len(pool)-need)
			next := x
			next.Remove(pool[a])
			next.Add(pool[b])
			if np := penalty(next); np <= p {
				x, p = next, np
				pool[a], pool[b] = pool[b], pool[a]
			}
		}
		if slices.Contains(done, x) {
			continue
		}
		similar := 0
		for _, h := range done {
			c := x.Common(h)
			similar += c * c
		}
		if v := p*10_000_000 + similar; v < score {
			best, score = x, v
		}
		if p == 0 {
			found++
		} else if try > 40 && found == 0 && score >= 20_000_000 {
			break
		}
	}
	return best, !best.Empty()
}
