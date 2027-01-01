// Package app é o servidor: banco de dados, login e API.
package app

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"

	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

const schema = `
CREATE TABLE IF NOT EXISTS users(
  id INTEGER PRIMARY KEY, username TEXT NOT NULL UNIQUE COLLATE NOCASE,
  hash TEXT NOT NULL, admin INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS sessions(
  token TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS draws(
  number INTEGER PRIMARY KEY, date TEXT NOT NULL, mask INTEGER NOT NULL,
  prize14 REAL NOT NULL DEFAULT 0, prize15 REAL NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS bets(
  id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  contest INTEGER NOT NULL, mask INTEGER NOT NULL, created INTEGER NOT NULL,
  UNIQUE(user_id, contest, mask));`

const sessionTTL = 30 * 24 * time.Hour

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Admin    bool   `json:"admin"`
}

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Seed carrega o histórico embutido quando o banco está vazio.
func (s *Store) Seed(csv string) error {
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM draws").Scan(&n); err != nil || n > 0 {
		return err
	}
	draws := []loto.Draw{}
	for i, line := range strings.Split(strings.TrimSpace(csv), "\n")[1:] {
		f := strings.Split(strings.TrimSpace(line), ";")
		if len(f) != 5 {
			return fmt.Errorf("linha %d inválida no histórico", i+2)
		}
		d := loto.Draw{Date: f[1]}
		d.Number, _ = strconv.Atoi(f[0])
		d.Prize14, _ = strconv.ParseFloat(f[3], 64)
		d.Prize15, _ = strconv.ParseFloat(f[4], 64)
		nums := []int{}
		for _, t := range strings.Fields(f[2]) {
			v, _ := strconv.Atoi(t)
			nums = append(nums, v)
		}
		d.Mask = loto.NewMask(nums)
		draws = append(draws, d)
	}
	return s.SaveDraws(draws)
}

// SaveDraws grava ou corrige concursos.
func (s *Store) SaveDraws(draws []loto.Draw) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, d := range draws {
		if d.Number < 1 || d.Mask.Count() != 15 {
			return fmt.Errorf("concurso %d: informe 15 dezenas diferentes de 1 a 25", d.Number)
		}
		_, err := tx.Exec(`INSERT INTO draws(number,date,mask,prize14,prize15) VALUES(?,?,?,?,?)
			ON CONFLICT(number) DO UPDATE SET date=excluded.date, mask=excluded.mask,
			prize14=excluded.prize14, prize15=excluded.prize15`,
			d.Number, d.Date, d.Mask, d.Prize14, d.Prize15)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Draws() ([]loto.Draw, error) {
	rows, err := s.db.Query("SELECT number,date,mask,prize14,prize15 FROM draws ORDER BY number")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []loto.Draw{}
	for rows.Next() {
		var d loto.Draw
		if err := rows.Scan(&d.Number, &d.Date, &d.Mask, &d.Prize14, &d.Prize15); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) LastNumber() (n int, err error) {
	err = s.db.QueryRow("SELECT coalesce(max(number),0) FROM draws").Scan(&n)
	return
}

var errUser = errors.New("usuário de 3 a 30 caracteres e senha de 8 a 72")

func hashPassword(p string) (string, error) {
	if len(p) < 8 || len(p) > 72 {
		return "", errUser
	}
	h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(h), err
}

func (s *Store) CreateUser(name, password string, admin bool) error {
	name = strings.TrimSpace(name)
	if len(name) < 3 || len(name) > 30 {
		return errUser
	}
	h, err := hashPassword(password)
	if err != nil {
		return err
	}
	if _, err = s.db.Exec("INSERT INTO users(username,hash,admin) VALUES(?,?,?)", name, h, admin); err != nil {
		return errors.New("esse usuário já existe")
	}
	return nil
}

// SetPassword troca a senha e encerra as sessões abertas do usuário.
func (s *Store) SetPassword(id int64, password string) error {
	h, err := hashPassword(password)
	if err != nil {
		return err
	}
	if _, err = s.db.Exec("UPDATE users SET hash=? WHERE id=?", h, id); err != nil {
		return err
	}
	_, err = s.db.Exec("DELETE FROM sessions WHERE user_id=?", id)
	return err
}

func (s *Store) Users() ([]User, error) {
	rows, err := s.db.Query("SELECT id,username,admin FROM users ORDER BY username")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.Admin); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("senha-inexistente"), bcrypt.DefaultCost)

func (s *Store) Authenticate(name, password string) (User, bool) {
	var u User
	hash := string(dummyHash) // mantém o mesmo tempo de resposta para usuário inexistente
	err := s.db.QueryRow("SELECT id,username,admin,hash FROM users WHERE username=?", name).Scan(&u.ID, &u.Username, &u.Admin, &hash)
	ok := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
	return u, err == nil && ok
}

func digest(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func (s *Store) NewSession(userID int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	s.db.Exec("DELETE FROM sessions WHERE expires<?", time.Now().Unix())
	_, err := s.db.Exec("INSERT INTO sessions(token,user_id,expires) VALUES(?,?,?)",
		digest(token), userID, time.Now().Add(sessionTTL).Unix())
	return token, err
}

func (s *Store) SessionUser(token string) (User, bool) {
	var u User
	err := s.db.QueryRow(`SELECT u.id,u.username,u.admin FROM sessions s JOIN users u ON u.id=s.user_id
		WHERE s.token=? AND s.expires>?`, digest(token), time.Now().Unix()).Scan(&u.ID, &u.Username, &u.Admin)
	return u, err == nil
}

func (s *Store) EndSession(token string) {
	s.db.Exec("DELETE FROM sessions WHERE token=?", digest(token))
}

// Bet é um jogo salvo, já conferido quando o concurso tem resultado.
type Bet struct {
	ID      int64   `json:"id"`
	Contest int     `json:"contest"`
	Numbers []int   `json:"numbers"`
	Drawn   bool    `json:"drawn"`
	Hits    int     `json:"hits"`
	Matched []int   `json:"matched"`
	Prize   float64 `json:"prize"`
}

func (s *Store) SaveBets(userID int64, contest int, games []loto.Mask) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, g := range games {
		_, err := tx.Exec("INSERT OR IGNORE INTO bets(user_id,contest,mask,created) VALUES(?,?,?,?)",
			userID, contest, g, time.Now().Unix())
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Bets(userID int64) ([]Bet, error) {
	rows, err := s.db.Query(`SELECT b.id,b.contest,b.mask,d.mask,d.prize14,d.prize15
		FROM bets b LEFT JOIN draws d ON d.number=b.contest
		WHERE b.user_id=? ORDER BY b.contest DESC, b.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bet{}
	for rows.Next() {
		var b Bet
		var mask loto.Mask
		var drawn sql.NullInt64
		var p14, p15 sql.NullFloat64
		if err := rows.Scan(&b.ID, &b.Contest, &mask, &drawn, &p14, &p15); err != nil {
			return nil, err
		}
		b.Numbers, b.Matched = mask.Numbers(), []int{}
		if drawn.Valid {
			hit := mask & loto.Mask(drawn.Int64)
			b.Drawn, b.Hits, b.Matched = true, hit.Count(), hit.Numbers()
			b.Prize = loto.Prize(b.Hits, loto.Draw{Prize14: p14.Float64, Prize15: p15.Float64})
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// DeleteBet apaga um jogo do próprio usuário enquanto o concurso não saiu.
func (s *Store) DeleteBet(userID, id int64) error {
	res, err := s.db.Exec(`DELETE FROM bets WHERE id=? AND user_id=?
		AND contest NOT IN (SELECT number FROM draws)`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("jogo não encontrado ou já conferido")
	}
	return nil
}
