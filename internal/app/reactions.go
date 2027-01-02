package app

// Reações prontas no mural: sem texto livre, para não haver o que moderar.

import (
	"database/sql"
	"errors"
	"slices"
)

// reactionKinds são as reações aceitas, na ordem em que aparecem na tela.
var reactionKinds = []string{"sorte", "parabens", "quase"}

var errNoPost = errors.New("esse jogo não está no mural")

// React marca ou desmarca a reação de uma pessoa em um jogo de outra que esteja no mural.
func (s *Server) React(userID, ticket int64, kind string, on bool) error {
	if !slices.Contains(reactionKinds, kind) {
		return errors.New("reação desconhecida")
	}
	if !on {
		_, err := s.store.db.Exec("DELETE FROM reactions WHERE ticket_id=? AND user_id=? AND kind=?", ticket, userID, kind)
		return err
	}
	var author, created int64
	var date string
	err := s.store.db.QueryRow(`SELECT t.user_id,t.created,r.date FROM tickets t
		JOIN users u ON u.id=t.user_id JOIN results r ON r.game=t.game AND r.number=t.contest
		WHERE t.id=? AND u.wall<>'off' AND u.blocked=0 AND t.private=0 AND t.hidden=0`, ticket).Scan(&author, &created, &date)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !beforeDraw(created, date, s.opt.CutoffHour)) {
		return errNoPost
	}
	if err != nil {
		return err
	}
	if author == userID {
		return errors.New("as reações são para os jogos dos outros")
	}
	_, err = s.store.db.Exec("INSERT OR IGNORE INTO reactions(ticket_id,user_id,kind) VALUES(?,?,?)", ticket, userID, kind)
	return err
}

// reactions devolve quantas pessoas reagiram de cada forma e o que o visitante já marcou.
func (s *Store) reactions(ticket, viewer int64) (map[string]int, []string, error) {
	rows, err := s.db.Query(`SELECT r.kind,count(*),coalesce(sum(r.user_id=?),0) FROM reactions r
		JOIN users u ON u.id=r.user_id WHERE r.ticket_id=? AND u.blocked=0 GROUP BY r.kind`, viewer, ticket)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	counts, mine := map[string]int{}, []string{}
	for rows.Next() {
		var kind string
		var total, own int
		if err := rows.Scan(&kind, &total, &own); err != nil {
			return nil, nil, err
		}
		counts[kind] = total
		if own > 0 {
			mine = append(mine, kind)
		}
	}
	return counts, mine, rows.Err()
}
