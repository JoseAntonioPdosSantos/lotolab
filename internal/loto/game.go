package loto

import "fmt"

// Game descreve uma modalidade.
type Game struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Min   int     `json:"min"`   // menor dezena
	N     int     `json:"n"`     // quantas dezenas existem
	Pick  int     `json:"pick"`  // dezenas da aposta simples
	Drawn int     `json:"drawn"` // dezenas sorteadas
	Sets  int     `json:"sets"`  // sorteios por concurso
	Price float64 `json:"price"`
	Tiers []int   `json:"tiers"` // quantidades de acertos premiadas
	Note  string  `json:"note,omitempty"`
	// Valores fixos usados quando o concurso não informa o prêmio.
	Fixed map[int]float64 `json:"-"`
}

// Games lista as modalidades disponíveis, na ordem de exibição.
var Games = []*Game{
	{ID: "lotofacil", Name: "Lotofácil", Min: 1, N: 25, Pick: 15, Drawn: 15, Sets: 1, Price: 3.5,
		Tiers: []int{11, 12, 13, 14, 15}, Fixed: map[int]float64{11: 7, 12: 14, 13: 35}},
	{ID: "megasena", Name: "Mega-Sena", Min: 1, N: 60, Pick: 6, Drawn: 6, Sets: 1, Price: 6, Tiers: []int{4, 5, 6}},
	{ID: "quina", Name: "Quina", Min: 1, N: 80, Pick: 5, Drawn: 5, Sets: 1, Price: 3, Tiers: []int{2, 3, 4, 5}},
	{ID: "lotomania", Name: "Lotomania", Min: 0, N: 100, Pick: 50, Drawn: 20, Sets: 1, Price: 3,
		Tiers: []int{0, 15, 16, 17, 18, 19, 20}},
	{ID: "duplasena", Name: "Dupla Sena", Min: 1, N: 50, Pick: 6, Drawn: 6, Sets: 2, Price: 3, Tiers: []int{3, 4, 5, 6}},
	{ID: "diadesorte", Name: "Dia de Sorte", Min: 1, N: 31, Pick: 7, Drawn: 7, Sets: 1, Price: 2.5,
		Tiers: []int{4, 5, 6, 7}, Note: "O Mês da Sorte não é conferido."},
	{ID: "timemania", Name: "Timemania", Min: 1, N: 80, Pick: 10, Drawn: 7, Sets: 1, Price: 3.5,
		Tiers: []int{3, 4, 5, 6, 7}, Note: "O Time do Coração não é conferido."},
}

// Find localiza a modalidade; vazio significa Lotofácil.
func Find(id string) (*Game, error) {
	if id == "" {
		return Games[0], nil
	}
	for _, g := range Games {
		if g.ID == id {
			return g, nil
		}
	}
	return nil, fmt.Errorf("modalidade desconhecida")
}

// Set converte dezenas em conjunto, ignorando as que não existem no jogo.
func (g *Game) Set(nums []int) Set {
	var s Set
	for _, n := range nums {
		if i := n - g.Min; i >= 0 && i < g.N {
			s.Add(i)
		}
	}
	return s
}

// Numbers converte o conjunto de volta em dezenas.
func (g *Game) Numbers(s Set) []int {
	out := s.Indexes()
	for i := range out {
		out[i] += g.Min
	}
	return out
}

func (g *Game) All() Set {
	var s Set
	for i := range g.N {
		s.Add(i)
	}
	return s
}

// Valid informa se nums tem exatamente want dezenas diferentes do jogo.
func (g *Game) Valid(nums []int, want int) bool {
	return len(nums) == want && g.Set(nums).Count() == want
}

// Pays informa se a quantidade de acertos é premiada.
func (g *Game) Pays(hits int) bool {
	for _, t := range g.Tiers {
		if t == hits {
			return true
		}
	}
	return false
}

// Draw é um concurso. A Dupla Sena tem dois sorteios por concurso.
type Draw struct {
	Number int
	Date   string
	Sets   []Set
	Prizes []map[int]float64 // por sorteio: acertos → valor
}

// Score devolve os maiores acertos de um jogo no concurso e o prêmio somado.
func (g *Game) Score(game Set, d Draw) (hits int, prize float64) {
	for i, set := range d.Sets {
		h := game.Common(set)
		hits = max(hits, h)
		if !g.Pays(h) {
			continue
		}
		var v float64
		if i < len(d.Prizes) {
			v = d.Prizes[i][h]
		}
		if v == 0 {
			v = g.Fixed[h]
		}
		prize += v
	}
	return
}
