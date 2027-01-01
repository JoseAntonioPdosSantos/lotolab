package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

const caixaURL = "https://servicebus2.caixa.gov.br/portaldeloterias/api/lotofacil"

var client = &http.Client{Timeout: 20 * time.Second}

type caixaDraw struct {
	Numero int      `json:"numero"`
	Data   string   `json:"dataApuracao"`
	Dezena []string `json:"listaDezenas"`
	Rateio []struct {
		Faixa int     `json:"faixa"`
		Valor float64 `json:"valorPremio"`
	} `json:"listaRateioPremio"`
}

func fetch(ctx context.Context, url string) (loto.Draw, error) {
	var d loto.Draw
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return d, err
	}
	res, err := client.Do(req)
	if err != nil {
		return d, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return d, fmt.Errorf("a Caixa respondeu %s", res.Status)
	}
	var c caixaDraw
	if err := json.NewDecoder(res.Body).Decode(&c); err != nil {
		return d, err
	}
	nums := []int{}
	for _, t := range c.Dezena {
		n, _ := strconv.Atoi(t)
		nums = append(nums, n)
	}
	d = loto.Draw{Number: c.Numero, Date: c.Data, Mask: loto.NewMask(nums)}
	for _, r := range c.Rateio {
		switch r.Faixa { // faixa 1 = 15 acertos, faixa 2 = 14
		case 1:
			d.Prize15 = r.Valor
		case 2:
			d.Prize14 = r.Valor
		}
	}
	if d.Number < 1 || d.Mask.Count() != 15 {
		return d, fmt.Errorf("resposta inesperada da Caixa")
	}
	return d, nil
}

// Sync busca os concursos que faltam e devolve quantos foram gravados.
func (s *Store) Sync(ctx context.Context) (int, error) {
	latest, err := fetch(ctx, caixaURL)
	if err != nil {
		return 0, err
	}
	have, err := s.LastNumber()
	if err != nil {
		return 0, err
	}
	added := 0
	for n := have + 1; n <= latest.Number; n++ {
		d := latest
		if n != latest.Number {
			if d, err = fetch(ctx, caixaURL+"/"+strconv.Itoa(n)); err != nil {
				return added, err
			}
		}
		if err := s.SaveDraws([]loto.Draw{d}); err != nil {
			return added, err
		}
		added++
	}
	return added, nil
}
