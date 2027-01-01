package app

import (
	"bufio"
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"

	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

// record é a forma de um concurso no banco, com as dezenas por sorteio.
type record struct {
	Sets   [][]int           `json:"s"`
	Prizes []map[int]float64 `json:"p,omitempty"`
}

// Result é um concurso como chega da Caixa, da planilha ou da digitação.
type Result struct {
	Number int
	Date   string
	record
}

func (r Result) validate(g *loto.Game) error {
	if r.Number < 1 || len(r.Sets) != g.Sets {
		return fmt.Errorf("concurso %d: informe %d sorteio(s)", r.Number, g.Sets)
	}
	for _, s := range r.Sets {
		if !g.Valid(s, g.Drawn) {
			return fmt.Errorf("concurso %d: informe %d dezenas diferentes de %d a %d", r.Number, g.Drawn, g.Min, g.Min+g.N-1)
		}
	}
	return nil
}

// SaveResults grava ou corrige concursos de uma modalidade.
func (s *Store) SaveResults(g *loto.Game, results []Result) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range results {
		if err := r.validate(g); err != nil {
			return err
		}
		if err := insertResult(tx, g.ID, r, true); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.cache, g.ID)
	s.mu.Unlock()
	return nil
}

func insertResult(tx *sql.Tx, game string, r Result, replace bool) error {
	b, err := json.Marshal(r.record)
	if err != nil {
		return err
	}
	conflict := "NOTHING"
	if replace {
		conflict = "UPDATE SET date=excluded.date, data=excluded.data"
	}
	_, err = tx.Exec("INSERT INTO results(game,number,date,data) VALUES(?,?,?,?) ON CONFLICT(game,number) DO "+conflict,
		game, r.Number, r.Date, string(b))
	return err
}

// Draws devolve o histórico da modalidade, em ordem. O resultado não deve ser alterado.
func (s *Store) Draws(g *loto.Game) ([]loto.Draw, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.cache[g.ID]; ok {
		return d, nil
	}
	rows, err := s.db.Query("SELECT number,date,data FROM results WHERE game=? ORDER BY number", g.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []loto.Draw{}
	for rows.Next() {
		var d loto.Draw
		var data string
		var r record
		if err := rows.Scan(&d.Number, &d.Date, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &r); err != nil {
			return nil, err
		}
		for _, nums := range r.Sets {
			d.Sets = append(d.Sets, g.Set(nums))
		}
		d.Prizes = r.Prizes
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.cache[g.ID] = out
	return out, nil
}

func (s *Store) LastNumber(g *loto.Game) (n int, err error) {
	err = s.db.QueryRow("SELECT coalesce(max(number),0) FROM results WHERE game=?", g.ID).Scan(&n)
	return
}

// Seed carrega o histórico embutido das modalidades vazias e traz os dados da versão anterior.
func (s *Store) Seed(files fs.FS) error {
	for _, g := range loto.Games {
		n, err := s.LastNumber(g)
		if err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		f, err := files.Open(g.ID + ".jsonl.gz")
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		results, err := readSeed(g, f)
		f.Close()
		if err != nil {
			return fmt.Errorf("histórico de %s: %w", g.Name, err)
		}
		if err := s.SaveResults(g, results); err != nil {
			return err
		}
	}
	return s.migrateLegacy()
}

func readSeed(g *loto.Game, r io.Reader) ([]Result, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	out := []Result{}
	lines := bufio.NewScanner(z)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var c caixaDraw
		if err := json.Unmarshal(lines.Bytes(), &c); err != nil {
			return nil, err
		}
		res := c.result(g)
		if res.validate(g) != nil {
			continue // concurso sem dezenas publicadas
		}
		out = append(out, res)
	}
	return out, lines.Err()
}

func legacyNumbers(mask int64) []int {
	out := []int{}
	for i := range 25 {
		if mask&(1<<i) != 0 {
			out = append(out, i+1)
		}
	}
	return out
}

// migrateLegacy converte as tabelas da versão só com Lotofácil. As antigas são mantidas com o sufixo _v1.
func (s *Store) migrateLegacy() error {
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='bets'").Scan(&n); err != nil || n == 0 {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	type bet struct{ user, contest, mask, created int64 }
	bets := []bet{}
	rows, err := tx.Query("SELECT user_id,contest,mask,created FROM bets")
	if err != nil {
		return err
	}
	for rows.Next() {
		var b bet
		if err := rows.Scan(&b.user, &b.contest, &b.mask, &b.created); err != nil {
			return err
		}
		bets = append(bets, b)
	}
	rows.Close()
	for _, b := range bets {
		_, err := tx.Exec("INSERT OR IGNORE INTO tickets(user_id,game,contest,numbers,created) VALUES(?,?,?,?,?)",
			b.user, "lotofacil", b.contest, joinNumbers(legacyNumbers(b.mask)), b.created)
		if err != nil {
			return err
		}
	}

	results := []Result{}
	rows, err = tx.Query("SELECT number,date,mask,prize14,prize15 FROM draws")
	if err != nil {
		return err
	}
	for rows.Next() {
		var r Result
		var mask int64
		var p14, p15 float64
		if err := rows.Scan(&r.Number, &r.Date, &mask, &p14, &p15); err != nil {
			return err
		}
		r.Sets, r.Prizes = [][]int{legacyNumbers(mask)}, []map[int]float64{{14: p14, 15: p15}}
		results = append(results, r)
	}
	rows.Close()
	for _, r := range results {
		if err := insertResult(tx, "lotofacil", r, false); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("ALTER TABLE bets RENAME TO bets_v1; ALTER TABLE draws RENAME TO draws_v1"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.mu.Lock()
	clear(s.cache)
	s.mu.Unlock()
	return nil
}

func joinNumbers(nums []int) string {
	t := make([]string, len(nums))
	for i, n := range nums {
		t[i] = strconv.Itoa(n)
	}
	return strings.Join(t, " ")
}

func splitNumbers(s string) []int {
	out := []int{}
	for _, t := range strings.Fields(s) {
		if n, err := strconv.Atoi(t); err == nil {
			out = append(out, n)
		}
	}
	return out
}
