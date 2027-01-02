package app

// Acompanhamento dos jogos: fechamento do concurso, resumo, preferências e avisos.

import (
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"
	_ "time/tzdata" // a imagem de produção não precisa ter os fusos instalados

	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

// warningPause é por quanto tempo o aviso sobre as apostas fica dispensado.
const warningPause = 30 * 24 * time.Hour

var brasilia = func() *time.Location {
	l, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic(err)
	}
	return l
}()

// closesAt é o momento em que o concurso sorteado em date (dd/mm/aaaa) deixa de aceitar jogos.
// Sorteios de domingo são de manhã, e as apostas encerram no sábado às 22h.
func closesAt(date string, hour int) (time.Time, error) {
	d, err := time.ParseInLocation("02/01/2006", date, brasilia)
	if err != nil {
		return d, err
	}
	if d.Weekday() == time.Sunday {
		d, hour = d.AddDate(0, 0, -1), 22
	}
	return time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, brasilia), nil
}

// SetSchedule guarda a data do próximo concurso informada pela Caixa.
func (s *Store) SetSchedule(g *loto.Game, number int, date string) error {
	if _, err := time.Parse("02/01/2006", date); err != nil {
		return nil // a Caixa nem sempre informa
	}
	_, err := s.db.Exec(`INSERT INTO schedule(game,number,date) VALUES(?,?,?)
		ON CONFLICT(game) DO UPDATE SET number=excluded.number, date=excluded.date`, g.ID, number, date)
	return err
}

// closing devolve a data conhecida do sorteio e se o concurso já não aceita jogos.
// Concursos anteriores ao agendado também estão fechados.
func (s *Server) closing(g *loto.Game, contest int) (string, bool, error) {
	var number int
	var date string
	err := s.store.db.QueryRow("SELECT number,date FROM schedule WHERE game=?", g.ID).Scan(&number, &date)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	last, err := s.store.LastNumber(g)
	if err != nil || number <= last || contest > number {
		return "", false, err
	}
	hour := s.opt.CutoffHour
	if hour == 0 {
		hour = 19
	}
	closes, err := closesAt(date, hour)
	if err != nil {
		return "", false, err
	}
	return date, !s.now().Before(closes), nil
}

// GameSummary resume o último concurso conferido e os jogos pendentes de uma modalidade.
type GameSummary struct {
	Game    string  `json:"game"`
	Name    string  `json:"name"`
	Contest int     `json:"contest"` // zero: nenhum conferido ainda
	Date    string  `json:"date"`
	Games   int     `json:"games"`
	Won     int     `json:"won"`
	Best    int     `json:"best"`
	Prize   float64 `json:"prize"`
	Pending int     `json:"pending"`
	Fresh   bool    `json:"fresh"` // resultado que o usuário ainda não viu
}

func summarize(g *loto.Game, bets []Bet) GameSummary {
	out := GameSummary{Game: g.ID, Name: g.Name}
	for _, b := range bets { // do concurso mais novo para o mais antigo
		if !b.Drawn {
			out.Pending++
			continue
		}
		if out.Contest == 0 {
			out.Contest, out.Date = b.Contest, b.Date
		}
		if b.Contest == out.Contest {
			out.Games++
			out.Best = max(out.Best, b.Hits)
			out.Prize += b.Prize
			if b.Won {
				out.Won++
			}
		}
	}
	return out
}

// Summary lista as modalidades em que o usuário tem jogos.
func (s *Store) Summary(userID int64) ([]GameSummary, error) {
	out := []GameSummary{}
	for _, g := range loto.Games {
		bets, err := s.Bets(userID, g)
		if err != nil {
			return nil, err
		}
		if len(bets) == 0 {
			continue
		}
		sum := summarize(g, bets)
		var seen int
		err = s.db.QueryRow("SELECT contest FROM seen WHERE user_id=? AND game=?", userID, g.ID).Scan(&seen)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		sum.Fresh = sum.Contest > seen
		out = append(out, sum)
	}
	return out, nil
}

// MarkSeen registra o concurso mais novo que o usuário já viu.
func (s *Store) MarkSeen(userID int64, g *loto.Game, contest int) error {
	_, err := s.db.Exec(`INSERT INTO seen(user_id,game,contest) VALUES(?,?,?)
		ON CONFLICT(user_id,game) DO UPDATE SET contest=max(contest,excluded.contest)`, userID, g.ID, contest)
	return err
}

func (s *Store) SetNotify(userID int64, enabled bool) error {
	_, err := s.db.Exec("UPDATE users SET notify=? WHERE id=?", enabled, userID)
	return err
}

func (s *Store) HideWarning(userID int64, until time.Time) error {
	_, err := s.db.Exec("UPDATE users SET warning_until=? WHERE id=?", until.Unix(), userID)
	return err
}

// MailSender envia um e-mail em texto simples.
type MailSender func(to, subject, body string) error

// Notify avisa, uma única vez por concurso, quem pediu o e-mail de conferência.
// Sem envio configurado os concursos só são marcados, para não disparar atrasados depois.
func (s *Server) Notify() {
	if err := s.store.notify(s.opt.Mail); err != nil {
		log.Printf("avisos de conferência: %v", err)
	}
}

func (s *Store) notify(send MailSender) error {
	type item struct {
		user    int64
		game    string
		contest int
	}
	rows, err := s.db.Query(`SELECT DISTINCT t.user_id,t.game,t.contest FROM tickets t
		JOIN results r ON r.game=t.game AND r.number=t.contest
		WHERE NOT EXISTS (SELECT 1 FROM notified n WHERE n.user_id=t.user_id AND n.game=t.game AND n.contest=t.contest)`)
	if err != nil {
		return err
	}
	items := []item{}
	for rows.Next() {
		var i item
		if err := rows.Scan(&i.user, &i.game, &i.contest); err != nil {
			rows.Close()
			return err
		}
		items = append(items, i)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, i := range items {
		// Marca antes de enviar: uma falha perde o aviso, mas nunca o repete.
		res, err := s.db.Exec("INSERT OR IGNORE INTO notified(user_id,game,contest) VALUES(?,?,?)", i.user, i.game, i.contest)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 || send == nil {
			continue
		}
		var to string
		err = s.db.QueryRow("SELECT email FROM users WHERE id=? AND notify=1 AND email<>''", i.user).Scan(&to)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		g, err := loto.Find(i.game)
		if err != nil {
			continue
		}
		bets, err := s.Bets(i.user, g)
		if err != nil {
			return err
		}
		mine := []Bet{}
		for _, b := range bets {
			if b.Contest == i.contest {
				mine = append(mine, b)
			}
		}
		sum := summarize(g, mine)
		prize := "Desta vez nenhum jogo foi premiado."
		if sum.Won > 0 {
			prize = fmt.Sprintf("Jogos premiados: %d. Prêmio estimado: R$ %s.", sum.Won,
				strings.Replace(fmt.Sprintf("%.2f", sum.Prize), ".", ",", 1))
		}
		body := fmt.Sprintf("Seus jogos do concurso %d da %s foram conferidos.\n\nJogos: %d\nMelhor resultado: %d acertos\n%s\n\n"+
			"Confira os detalhes em \"Meus jogos\". Os valores são uma estimativa: vale o que estiver no comprovante da lotérica.\n"+
			"Para não receber mais este aviso, desmarque a opção em \"Meus jogos\".\n",
			i.contest, g.Name, sum.Games, sum.Best, prize)
		if err := send(to, fmt.Sprintf("%s %d: seus jogos foram conferidos", g.Name, i.contest), body); err != nil {
			log.Printf("aviso de conferência não enviado (usuário %d): %v", i.user, err)
		}
	}
	return nil
}

// SMTPSender envia por smtp:// (STARTTLS) ou smtps:// (TLS direto).
func SMTPSender(raw, from string) (MailSender, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "smtp" && u.Scheme != "smtps") || u.Hostname() == "" || u.Port() == "" {
		return nil, errors.New("SMTP_URL deve ser smtp://usuario:senha@servidor:porta")
	}
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return nil, errors.New("MAIL_FROM deve ser um endereço de e-mail")
	}
	return func(to, subject, body string) error {
		conn, err := (&net.Dialer{Timeout: 15 * time.Second}).Dial("tcp", u.Host)
		if err != nil {
			return err
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(30 * time.Second))
		config := &tls.Config{ServerName: u.Hostname()}
		if u.Scheme == "smtps" {
			conn = tls.Client(conn, config)
		}
		c, err := smtp.NewClient(conn, u.Hostname())
		if err != nil {
			return err
		}
		if ok, _ := c.Extension("STARTTLS"); ok && u.Scheme == "smtp" {
			if err := c.StartTLS(config); err != nil {
				return err
			}
		}
		if u.User != nil {
			password, _ := u.User.Password()
			// PlainAuth recusa enviar a senha sem TLS para um servidor remoto.
			if err := c.Auth(smtp.PlainAuth("", u.User.Username(), password, u.Hostname())); err != nil {
				return err
			}
		}
		if err := c.Mail(sender.Address); err != nil {
			return err
		}
		if err := c.Rcpt(to); err != nil {
			return err
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s",
			sender.String(), to, mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z),
			strings.ReplaceAll(body, "\n", "\r\n"))
		if err := w.Close(); err != nil {
			return err
		}
		return c.Quit()
	}, nil
}
