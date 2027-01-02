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
	"strings"
	"sync"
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
CREATE TABLE IF NOT EXISTS results(
  game TEXT NOT NULL, number INTEGER NOT NULL, date TEXT NOT NULL, data TEXT NOT NULL,
  PRIMARY KEY(game, number));
CREATE TABLE IF NOT EXISTS tickets(
  id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  game TEXT NOT NULL, contest INTEGER NOT NULL, numbers TEXT NOT NULL, created INTEGER NOT NULL,
  UNIQUE(user_id, game, contest, numbers));
CREATE TABLE IF NOT EXISTS schedule(
  game TEXT PRIMARY KEY, number INTEGER NOT NULL, date TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS seen(
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  game TEXT NOT NULL, contest INTEGER NOT NULL, PRIMARY KEY(user_id, game));
CREATE TABLE IF NOT EXISTS reactions(
  ticket_id INTEGER NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind TEXT NOT NULL, PRIMARY KEY(ticket_id, user_id, kind));
CREATE TABLE IF NOT EXISTS photos(
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  data BLOB NOT NULL, updated INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS notified(
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  game TEXT NOT NULL, contest INTEGER NOT NULL, PRIMARY KEY(user_id, game, contest));`

const sessionTTL = 30 * 24 * time.Hour

type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	Admin       bool   `json:"admin"`
	Email       string `json:"email"`
	PaidUntil   int64  `json:"paidUntil"`
	Full        bool   `json:"full"`        // plano completo ativo
	Notify      bool   `json:"notify"`      // aceita e-mail quando os jogos são conferidos
	HideWarning bool   `json:"hideWarning"` // dispensou o aviso sobre as apostas
	Wall        string `json:"wall"`        // publicação no mural: off, anon ou nick
	Nickname    string `json:"nickname"`    // apelido mostrado no mural
	Blocked     bool   `json:"blocked"`
	Photo       int64  `json:"photo"` // versão da foto; zero sem foto
}

const userColumns = "u.id,u.username,u.admin,u.email,u.paid_until,u.notify,u.warning_until,u.blocked,u.wall,u.nickname," +
	"coalesce((SELECT updated FROM photos p WHERE p.user_id=u.id),0)"

func scanUser(row interface{ Scan(...any) error }, extra ...any) (User, error) {
	var u User
	var warningUntil int64
	err := row.Scan(append([]any{&u.ID, &u.Username, &u.Admin, &u.Email, &u.PaidUntil, &u.Notify, &warningUntil, &u.Blocked, &u.Wall, &u.Nickname, &u.Photo}, extra...)...)
	u.Full = u.Admin || u.PaidUntil > time.Now().Unix()
	u.HideWarning = warningUntil > time.Now().Unix()
	return u, err
}

type Store struct {
	db    *sql.DB
	mu    sync.Mutex
	cache map[string][]loto.Draw
}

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
	return &Store{db: db, cache: map[string][]loto.Draw{}}, nil
}

// migrate acrescenta colunas novas a um banco já existente.
func migrate(db *sql.DB) error {
	columns := []struct{ name, ddl string }{
		{"email", "ALTER TABLE users ADD COLUMN email TEXT NOT NULL DEFAULT ''"},
		{"paid_until", "ALTER TABLE users ADD COLUMN paid_until INTEGER NOT NULL DEFAULT 0"},
		{"notify", "ALTER TABLE users ADD COLUMN notify INTEGER NOT NULL DEFAULT 0"},
		{"warning_until", "ALTER TABLE users ADD COLUMN warning_until INTEGER NOT NULL DEFAULT 0"},
		{"blocked", "ALTER TABLE users ADD COLUMN blocked INTEGER NOT NULL DEFAULT 0"},
		{"full_name", "ALTER TABLE users ADD COLUMN full_name TEXT NOT NULL DEFAULT ''"},
		{"birth", "ALTER TABLE users ADD COLUMN birth TEXT NOT NULL DEFAULT ''"},
		{"phone", "ALTER TABLE users ADD COLUMN phone TEXT NOT NULL DEFAULT ''"},
		{"city", "ALTER TABLE users ADD COLUMN city TEXT NOT NULL DEFAULT ''"},
		{"wall", "ALTER TABLE users ADD COLUMN wall TEXT NOT NULL DEFAULT 'off'"},
		{"nickname", "ALTER TABLE users ADD COLUMN nickname TEXT NOT NULL DEFAULT ''"},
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
	for _, c := range []struct{ name, ddl string }{
		{"private", "ALTER TABLE tickets ADD COLUMN private INTEGER NOT NULL DEFAULT 0"},
		{"hidden", "ALTER TABLE tickets ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0"},
	} {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM pragma_table_info('tickets') WHERE name=?", c.name).Scan(&n); err != nil {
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
	return u, err == nil && ok && !u.Blocked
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
		WHERE s.token=? AND s.expires>? AND u.blocked=0`, digest(token), time.Now().Unix()))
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
	Won     bool    `json:"won"`
	Prize   float64 `json:"prize"`
	Date    string  `json:"date,omitempty"` // data do sorteio
	Draw    [][]int `json:"draw,omitempty"` // dezenas sorteadas
	Private bool    `json:"private"`        // fora do mural por escolha do dono
	created int64
}

// SaveBets grava os jogos; limit maior que zero restringe o total por concurso.
func (s *Store) SaveBets(userID int64, g *loto.Game, contest int, games [][]int, limit int) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, nums := range games {
		if !g.Valid(nums, g.Pick) {
			return fmt.Errorf("cada jogo precisa de %d dezenas diferentes", g.Pick)
		}
		_, err := tx.Exec("INSERT OR IGNORE INTO tickets(user_id,game,contest,numbers,created) VALUES(?,?,?,?,?)",
			userID, g.ID, contest, joinNumbers(g.Numbers(g.Set(nums))), time.Now().Unix())
		if err != nil {
			return err
		}
	}
	if limit > 0 {
		var n int
		err := tx.QueryRow("SELECT count(*) FROM tickets WHERE user_id=? AND game=? AND contest=?", userID, g.ID, contest).Scan(&n)
		if err != nil {
			return err
		}
		if n > limit {
			return fmt.Errorf("o plano grátis guarda até %d jogos por concurso", limit)
		}
	}
	return tx.Commit()
}

// Bets devolve os jogos do usuário, do concurso mais novo para o mais antigo.
func (s *Store) Bets(userID int64, g *loto.Game) ([]Bet, error) {
	draws, err := s.Draws(g)
	if err != nil {
		return nil, err
	}
	byNumber := make(map[int]loto.Draw, len(draws))
	for _, d := range draws {
		byNumber[d.Number] = d
	}
	rows, err := s.db.Query(`SELECT id,contest,numbers,created,private
		FROM tickets WHERE user_id=? AND game=? ORDER BY contest DESC, id`, userID, g.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bet{}
	for rows.Next() {
		var b Bet
		var numbers string
		if err := rows.Scan(&b.ID, &b.Contest, &numbers, &b.created, &b.Private); err != nil {
			return nil, err
		}
		b.Numbers, b.Matched = splitNumbers(numbers), []int{}
		if d, ok := byNumber[b.Contest]; ok {
			check(g, d, b.Numbers, &b)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// check confere as dezenas de um jogo contra o concurso.
func check(g *loto.Game, d loto.Draw, numbers []int, b *Bet) {
	game := g.Set(numbers)
	var matched loto.Set
	b.Date = d.Date
	for _, set := range d.Sets {
		b.Draw = append(b.Draw, g.Numbers(set))
		matched = matched.Or(game.And(set))
		b.Won = b.Won || g.Pays(game.Common(set))
	}
	b.Drawn, b.Matched = true, g.Numbers(matched)
	b.Hits, b.Prize = g.Score(game, d)
}

// DeleteBet apaga um jogo do próprio usuário enquanto o concurso não saiu.
func (s *Store) DeleteBet(userID, id int64) error {
	res, err := s.db.Exec(`DELETE FROM tickets WHERE id=? AND user_id=? AND NOT EXISTS
		(SELECT 1 FROM results r WHERE r.game=tickets.game AND r.number=tickets.contest)`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("jogo não encontrado ou já conferido")
	}
	return nil
}
