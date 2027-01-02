package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

const caixaURL = "https://servicebus2.caixa.gov.br/portaldeloterias/api/"

var client = &http.Client{Timeout: 20 * time.Second}

type caixaDraw struct {
	Numero  int      `json:"numero"`
	Data    string   `json:"dataApuracao"`
	Dezena  []string `json:"listaDezenas"`
	Segundo []string `json:"listaDezenasSegundoSorteio"`
	Proximo string   `json:"dataProximoConcurso"`
	Rateio  []struct {
		Faixa     int     `json:"faixa"`
		Descricao string  `json:"descricaoFaixa"`
		Valor     float64 `json:"valorPremio"`
	} `json:"listaRateioPremio"`
}

func atoi(list []string) []int {
	out := []int{}
	for _, t := range list {
		if n, err := strconv.Atoi(t); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// result converte a resposta da Caixa. Na Dupla Sena as faixas do 2º sorteio vêm depois das do 1º.
func (c caixaDraw) result(g *loto.Game) Result {
	r := Result{Number: c.Numero, Date: c.Data}
	r.Sets = [][]int{atoi(c.Dezena)}
	if g.Sets == 2 {
		r.Sets = append(r.Sets, atoi(c.Segundo))
	}
	r.Prizes = make([]map[int]float64, g.Sets)
	for i := range r.Prizes {
		r.Prizes[i] = map[int]float64{}
	}
	for _, x := range c.Rateio {
		head, _, _ := strings.Cut(x.Descricao, " ")
		hits, err := strconv.Atoi(head)
		if err != nil || !g.Pays(hits) {
			continue // Mês da Sorte, Time do Coração
		}
		i := 0
		if _, seen := r.Prizes[0][hits]; seen && g.Sets == 2 {
			i = 1
		}
		r.Prizes[i][hits] = x.Valor
	}
	return r
}

func fetch(ctx context.Context, url string) (caixaDraw, error) {
	var c caixaDraw
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return c, err
	}
	res, err := client.Do(req)
	if err != nil {
		return c, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return c, fmt.Errorf("a Caixa respondeu %s", res.Status)
	}
	return c, json.NewDecoder(res.Body).Decode(&c)
}

// Sync busca os concursos que faltam e devolve quantos foram gravados.
func (s *Store) Sync(ctx context.Context, g *loto.Game) (int, error) {
	latest, err := fetch(ctx, caixaURL+g.ID)
	if err != nil {
		return 0, err
	}
	have, err := s.LastNumber(g)
	if err != nil {
		return 0, err
	}
	if err := s.SetSchedule(g, latest.Numero+1, latest.Proximo); err != nil {
		return 0, err
	}
	added := 0
	for n := have + 1; n <= latest.Numero; n++ {
		c := latest
		if n != latest.Numero {
			if c, err = fetch(ctx, caixaURL+g.ID+"/"+strconv.Itoa(n)); err != nil {
				return added, err
			}
		}
		if err := s.SaveResults(g, []Result{c.result(g)}); err != nil {
			return added, err
		}
		added++
	}
	return added, nil
}
