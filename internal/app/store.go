// Package app é o servidor: banco de dados, login e API.
package app

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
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
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Admin     bool   `json:"admin"`
	Email     string `json:"email"`
	PaidUntil int64  `json:"paidUntil"`
	Full      bool   `json:"full"` // plano completo ativo
}

const userColumns = "u.id,u.username,u.admin,u.email,u.paid_until"

func scanUser(row interface{ Scan(...any) error }, extra ...any) (User, error) {
	var u User
	err := row.Scan(append([]any{&u.ID, &u.Username, &u.Admin, &u.Email, &u.PaidUntil}, extra...)...)
	u.Full = u.Admin || u.PaidUntil > time.Now().Unix()
	return u, err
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
	if err := migrate(db); err != nil {
		return nil, err
	}
	return &Store{db}, nil
}

// migrate acrescenta colunas novas a um banco já existente.
func migrate(db *sql.DB) error {
	columns := []struct{ name, ddl string }{
		{"email", "ALTER TABLE users ADD COLUMN email TEXT NOT NULL DEFAULT ''"},
		{"paid_until", "ALTER TABLE users ADD COLUMN paid_until INTEGER NOT NULL DEFAULT 0"},
	}
	for _, c := range columns {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM pragma_table_info('users') WHERE name=?", c.name).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := db.Exec(c.ddl); err != nil {
				return err
			}
		}
	}
	_, err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS users_email ON users(email COLLATE NOCASE) WHERE email<>''")
	return err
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
	_, err := s.insertUser(name, "", password, admin)
	return err
}

var usernameRule = regexp.MustCompile(`^[\p{L}\p{N} ._-]{3,30}$`)

// Register cria uma conta no plano grátis.
func (s *Store) Register(name, email, password string) (int64, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 120 {
		return 0, errors.New("informe um e-mail válido")
	}
	return s.insertUser(name, email, password, false)
}

func (s *Store) insertUser(name, email, password string, admin bool) (int64, error) {
	name = strings.TrimSpace(name)
	if !usernameRule.MatchString(name) {
		return 0, errUser
	}
	h, err := hashPassword(password)
	if err != nil {
		return 0, err
	}
	res, err := s.db.Exec("INSERT INTO users(username,email,hash,admin) VALUES(?,?,?,?)", name, email, h, admin)
	if err != nil {
		return 0, errors.New("esse usuário ou e-mail já está cadastrado")
	}
	return res.LastInsertId()
}

// AddDays libera o plano completo, somando ao que ainda estiver valendo.
// Com days igual a zero, volta ao plano grátis.
func (s *Store) AddDays(id int64, days int) error {
	var err error
	if days == 0 {
		_, err = s.db.Exec("UPDATE users SET paid_until=0 WHERE id=?", id)
	} else {
		now := time.Now().Unix()
		_, err = s.db.Exec("UPDATE users SET paid_until=max(paid_until,?)+? WHERE id=?", now, days*86400, id)
	}
	return err
}

// DeleteUser apaga uma conta comum, com seus jogos e sessões.
func (s *Store) DeleteUser(id int64) error {
	res, err := s.db.Exec("DELETE FROM users WHERE id=? AND admin=0", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("conta não encontrada")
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
	rows, err := s.db.Query("SELECT " + userColumns + " FROM users u ORDER BY u.username")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("senha-inexistente"), bcrypt.DefaultCost)

// Authenticate aceita o nome de usuário ou o e-mail.
func (s *Store) Authenticate(name, password string) (User, bool) {
	hash := string(dummyHash) // mantém o mesmo tempo de resposta para usuário inexistente
	row := s.db.QueryRow("SELECT "+userColumns+`,u.hash FROM users u
		WHERE u.username=?1 OR (u.email<>'' AND u.email=lower(?1))`, name)
	u, err := scanUser(row, &hash)
	if err != nil {
		hash = string(dummyHash)
	}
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
	u, err := scanUser(s.db.QueryRow("SELECT "+userColumns+` FROM sessions s JOIN users u ON u.id=s.user_id
		WHERE s.token=? AND s.expires>?`, digest(token), time.Now().Unix()))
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

// SaveBets grava os jogos; limit maior que zero restringe o total por concurso.
func (s *Store) SaveBets(userID int64, contest int, games []loto.Mask, limit int) error {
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
	if limit > 0 {
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM bets WHERE user_id=? AND contest=?", userID, contest).Scan(&n); err != nil {
			return err
		}
		if n > limit {
			return fmt.Errorf("o plano grátis guarda até %d jogos por concurso", limit)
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
