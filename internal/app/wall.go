package app

// Mural: jogos salvos antes do sorteio e já conferidos, de quem aceitou publicar. Qualquer pessoa pode ver.

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

const (
	wallSize      = 60
	wallPerAuthor = 3 // jogos de cada pessoa por concurso, para ninguém ocupar o mural sozinho
	wallOff       = "off"
	wallAnonymous = "anon"
	wallNickname  = "nick"
)

var (
	nicknameRule  = regexp.MustCompile(`^[\p{L}\p{N} ._-]{3,20}$`)
	reservedNames = []string{"admin", "administrador", "lotolab", "caixa", "suporte", "moderador", "anonimo", "anônimo"}
)

// beforeDraw informa se o jogo foi salvo antes de o concurso fechar. Sem a data do sorteio, não dá para afirmar.
func beforeDraw(created int64, date string, hour int) bool {
	if hour == 0 {
		hour = 19
	}
	closes, err := closesAt(date, hour)
	return err == nil && created < closes.Unix()
}

// SetWall grava a escolha de publicação e o apelido.
func (s *Store) SetWall(userID int64, mode, nickname string) error {
	nickname = strings.TrimSpace(nickname)
	if mode != wallOff && mode != wallAnonymous && mode != wallNickname {
		return errors.New("escolha como quer publicar")
	}
	if nickname == "" && mode == wallNickname {
		return errors.New("informe um apelido para aparecer no mural")
	}
	if nickname != "" {
		if !nicknameRule.MatchString(nickname) || slices.Contains(reservedNames, strings.ToLower(nickname)) {
			return errors.New("apelido de 3 a 20 letras ou números; alguns nomes são reservados")
		}
		var taken int
		// Nem o apelido nem o nome de usuário de outra pessoa.
		err := s.db.QueryRow("SELECT count(*) FROM users WHERE id<>?1 AND (nickname=?2 COLLATE NOCASE OR username=?2)",
			userID, nickname).Scan(&taken)
		if err != nil {
			return err
		}
		if taken > 0 {
			return errors.New("esse apelido já está em uso")
		}
	}
	_, err := s.db.Exec("UPDATE users SET wall=?, nickname=? WHERE id=?", mode, nickname, userID)
	return err
}

// SetPrivate esconde ou libera um jogo do próprio usuário.
func (s *Store) SetPrivate(userID, ticket int64, private bool) error {
	res, err := s.db.Exec("UPDATE tickets SET private=? WHERE id=? AND user_id=?", private, ticket, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("jogo não encontrado")
	}
	return nil
}

// HidePost é a moderação: o jogo sai do mural e o dono não consegue recolocar.
func (s *Store) HidePost(ticket int64) error {
	_, err := s.db.Exec("UPDATE tickets SET hidden=1 WHERE id=?", ticket)
	return err
}

// Post é um jogo no mural. Não leva valor em dinheiro nem identifica quem não quis aparecer.
type Post struct {
	ID        int64          `json:"id"`
	Game      string         `json:"game"`
	Name      string         `json:"name"`
	Min       int            `json:"min"`
	N         int            `json:"n"`
	Contest   int            `json:"contest"`
	Date      string         `json:"date"`
	SavedAt   int64          `json:"savedAt"` // prova de que foi antes do sorteio
	Numbers   []int          `json:"numbers"`
	Matched   []int          `json:"matched"`
	Hits      int            `json:"hits"`
	Won       bool           `json:"won"`    // o jogo ficou em uma faixa premiada
	Author    string         `json:"author"` // vazio: anônimo
	Photo     bool           `json:"photo"`
	Mine      bool           `json:"mine"`
	Reactions map[string]int `json:"reactions"` // tipo → quantas pessoas
	Reacted   []string       `json:"reacted"`   // o que quem está vendo marcou
	Checked   int            `json:"checked"`   // jogos conferidos na plataforma nesse concurso
	Prized    int            `json:"prized"`    // quantos deles ficaram em faixa premiada
}

// Wall lista os jogos publicados, do sorteio mais recente para o mais antigo. viewer zero é um visitante.
func (s *Server) Wall(viewer int64) ([]Post, error) {
	rows, err := s.store.db.Query(`SELECT t.id,t.game,t.contest,t.numbers,t.created,r.date,u.id,u.wall,u.nickname,
		EXISTS(SELECT 1 FROM photos f WHERE f.user_id=u.id)
		FROM tickets t
		JOIN users u ON u.id=t.user_id
		JOIN results r ON r.game=t.game AND r.number=t.contest
		WHERE u.wall<>'off' AND u.blocked=0 AND t.private=0 AND t.hidden=0
		ORDER BY substr(r.date,7,4)||substr(r.date,4,2)||substr(r.date,1,2) DESC, t.id DESC LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type found struct {
		Post
		author int64
	}
	all := []found{}
	for rows.Next() {
		var p found
		var numbers, mode, nickname string
		var photo bool
		if err := rows.Scan(&p.ID, &p.Game, &p.Contest, &numbers, &p.SavedAt, &p.Date, &p.author, &mode, &nickname, &photo); err != nil {
			return nil, err
		}
		if !beforeDraw(p.SavedAt, p.Date, s.opt.CutoffHour) {
			continue
		}
		p.Numbers, p.Mine = splitNumbers(numbers), p.author == viewer
		if mode == wallNickname {
			p.Author, p.Photo = nickname, photo
		}
		all = append(all, p)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	type contest struct {
		game   string
		number int
	}
	totals := map[contest][2]int{}
	shown := map[[2]any]int{}
	out := []Post{}
	for _, p := range all {
		if len(out) == wallSize {
			break
		}
		g, err := loto.Find(p.Game)
		if err != nil {
			continue
		}
		draws, err := s.store.Draws(g)
		if err != nil {
			return nil, err
		}
		d, ok := drawNumber(draws, p.Contest)
		key := contest{p.Game, p.Contest}
		if !ok || shown[[2]any{p.author, key}] == wallPerAuthor {
			continue
		}
		shown[[2]any{p.author, key}]++
		var b Bet
		check(g, d, p.Numbers, &b)
		p.Name, p.Min, p.N, p.Matched, p.Hits, p.Won = g.Name, g.Min, g.N, b.Matched, b.Hits, b.Won
		total, done := totals[key]
		if !done {
			if total, err = s.store.contestTotals(g, d, s.opt.CutoffHour); err != nil {
				return nil, err
			}
			totals[key] = total
		}
		p.Checked, p.Prized = total[0], total[1]
		if p.Reactions, p.Reacted, err = s.store.reactions(p.ID, viewer); err != nil {
			return nil, err
		}
		out = append(out, p.Post)
	}
	return out, nil
}

func drawNumber(draws []loto.Draw, number int) (loto.Draw, bool) {
	for i := len(draws) - 1; i >= 0; i-- {
		if draws[i].Number == number {
			return draws[i], true
		}
	}
	return loto.Draw{}, false
}

// contestTotals conta todos os jogos salvos antes do sorteio e quantos ficaram em faixa premiada.
func (s *Store) contestTotals(g *loto.Game, d loto.Draw, hour int) (total [2]int, err error) {
	rows, err := s.db.Query("SELECT numbers,created FROM tickets WHERE game=? AND contest=?", g.ID, d.Number)
	if err != nil {
		return total, err
	}
	defer rows.Close()
	for rows.Next() {
		var numbers string
		var created int64
		if err := rows.Scan(&numbers, &created); err != nil {
			return total, err
		}
		if !beforeDraw(created, d.Date, hour) {
			continue
		}
		var b Bet
		check(g, d, splitNumbers(numbers), &b)
		total[0]++
		if b.Won {
			total[1]++
		}
	}
	return total, rows.Err()
}

// AuthorPhoto devolve a foto de um autor que aparece com apelido em um jogo visível.
func (s *Store) AuthorPhoto(ticket int64) (data []byte, err error) {
	err = s.db.QueryRow(`SELECT f.data FROM tickets t JOIN users u ON u.id=t.user_id
		JOIN photos f ON f.user_id=u.id JOIN results r ON r.game=t.game AND r.number=t.contest
		WHERE t.id=? AND u.wall='nick' AND u.blocked=0 AND t.private=0 AND t.hidden=0`, ticket).Scan(&data)
	return
}
