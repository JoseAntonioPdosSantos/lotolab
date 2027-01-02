package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

const (
	cookieName = "lotolab_session"
	freeGames  = 3 // jogos por geração e por concurso no plano grátis
)

// Options configura o cadastro e os planos.
type Options struct {
	SecureCookie bool
	Signup       bool   // permite criar conta pela tela de login
	TrustProxy   bool   // usa o IP informado pelo túnel
	Price        string // texto exibido, como "R$ 9,90"
	PixKey       string
	Contact      string
	CutoffHour   int        // hora de Brasília em que o salvamento fecha no dia do sorteio; zero usa 19
	Mail         MailSender // nulo desliga os avisos por e-mail
}

type Server struct {
	store  *Store
	opt    Options
	static fs.FS

	mu    sync.Mutex
	fails map[string]attempt
	heavy chan struct{} // limita cálculos pesados simultâneos
	now   func() time.Time
}

type attempt struct {
	count int
	until time.Time
}

func NewServer(store *Store, static fs.FS, opt Options) *Server {
	return &Server{store: store, static: static, opt: opt,
		fails: map[string]attempt{}, heavy: make(chan struct{}, 2), now: time.Now}
}

type handler func(w http.ResponseWriter, r *http.Request, u User) (any, error)

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v); err != nil {
		return errors.New("dados inválidos")
	}
	return nil
}

func (s *Server) auth(admin bool, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			fail(w, http.StatusUnauthorized, "faça login")
			return
		}
		u, ok := s.store.SessionUser(c.Value)
		if !ok {
			fail(w, http.StatusUnauthorized, "faça login")
			return
		}
		if admin && !u.Admin {
			fail(w, http.StatusForbidden, "somente o administrador")
			return
		}
		out, err := h(w, r, u)
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		reply(w, http.StatusOK, out)
	}
}

var ok = map[string]bool{"ok": true}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password string }
	if err := decode(r, &in); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	host := s.clientIP(r)
	key := host + "|" + strings.ToLower(in.Username)
	s.mu.Lock()
	a := s.fails[key]
	s.mu.Unlock()
	if a.count >= 5 && time.Now().Before(a.until) {
		fail(w, http.StatusTooManyRequests, "muitas tentativas, aguarde um minuto")
		return
	}
	u, valid := s.store.Authenticate(in.Username, in.Password)
	s.mu.Lock()
	if valid {
		delete(s.fails, key)
	} else {
		if len(s.fails) > 10000 {
			clear(s.fails)
		}
		s.fails[key] = attempt{a.count + 1, time.Now().Add(time.Minute)}
	}
	s.mu.Unlock()
	if !valid {
		fail(w, http.StatusUnauthorized, "usuário ou senha incorretos")
		return
	}
	s.startSession(w, u)
}

func (s *Server) clientIP(r *http.Request) string {
	if ip := r.Header.Get("Cf-Connecting-Ip"); s.opt.TrustProxy && ip != "" {
		return ip
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

func (s *Server) startSession(w http.ResponseWriter, u User) {
	token, err := s.store.NewSession(u.ID)
	if err != nil {
		fail(w, http.StatusInternalServerError, "não foi possível entrar")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, Secure: s.opt.SecureCookie, SameSite: http.SameSiteStrictMode})
	reply(w, http.StatusOK, u)
}

// signup cria a conta e já entra. Há um limite de cadastros por endereço.
func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	if !s.opt.Signup {
		fail(w, http.StatusForbidden, "o cadastro está fechado")
		return
	}
	var in struct {
		Username, Email, Password string
		Accept, Adult             bool
	}
	if err := decode(r, &in); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if !in.Adult {
		fail(w, http.StatusBadRequest, "o lotolab é só para maiores de 18 anos")
		return
	}
	if !in.Accept {
		fail(w, http.StatusBadRequest, "é preciso aceitar os termos")
		return
	}
	key := "cadastro|" + s.clientIP(r)
	s.mu.Lock()
	a := s.fails[key]
	if time.Now().After(a.until) {
		a = attempt{until: time.Now().Add(time.Hour)}
	}
	a.count++
	if len(s.fails) > 10000 {
		clear(s.fails)
	}
	s.fails[key] = a
	s.mu.Unlock()
	if a.count > 10 {
		fail(w, http.StatusTooManyRequests, "muitos cadastros, tente mais tarde")
		return
	}
	id, err := s.store.Register(in.Username, in.Email, in.Password)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	s.startSession(w, User{ID: id, Username: strings.TrimSpace(in.Username), Email: strings.ToLower(strings.TrimSpace(in.Email))})
}

func (s *Server) history(id string) (*loto.Game, []loto.Draw, error) {
	g, err := loto.Find(id)
	if err != nil {
		return nil, nil, err
	}
	draws, err := s.store.Draws(g)
	if err != nil || len(draws) == 0 {
		return nil, nil, errors.New("sem histórico para essa modalidade")
	}
	return g, draws, nil
}

// Handler monta as rotas da API e entrega a interface.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /api/login", s.login)
	m.HandleFunc("POST /api/signup", s.signup)
	m.HandleFunc("GET /api/config", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"signup": s.opt.Signup, "price": s.opt.Price,
			"pixKey": s.opt.PixKey, "contact": s.opt.Contact, "freeGames": freeGames, "mail": s.opt.Mail != nil})
	})
	m.HandleFunc("POST /api/logout", s.auth(false, func(w http.ResponseWriter, r *http.Request, _ User) (any, error) {
		if c, err := r.Cookie(cookieName); err == nil {
			s.store.EndSession(c.Value)
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1})
		return ok, nil
	}))
	m.HandleFunc("GET /api/me", s.auth(false, func(_ http.ResponseWriter, _ *http.Request, u User) (any, error) {
		return u, nil
	}))
	m.HandleFunc("POST /api/password", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		var in struct{ Current, Password string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if _, valid := s.store.Authenticate(u.Username, in.Current); !valid {
			return nil, errors.New("senha atual incorreta")
		}
		return ok, s.store.SetPassword(u.ID, in.Password)
	}))

	m.HandleFunc("GET /api/games", s.auth(false, func(http.ResponseWriter, *http.Request, User) (any, error) {
		type info struct {
			*loto.Game
			LastNumber int    `json:"lastNumber"`
			LastDate   string `json:"lastDate"`
			NextDate   string `json:"nextDate,omitempty"` // data do próximo sorteio, se conhecida
			NextClosed bool   `json:"nextClosed"`         // não aceita mais jogos para o próximo
		}
		out := []info{}
		for _, g := range loto.Games {
			draws, err := s.store.Draws(g)
			if err != nil {
				return nil, err
			}
			if len(draws) > 0 {
				last := draws[len(draws)-1]
				date, closed, err := s.closing(g, last.Number+1)
				if err != nil {
					return nil, err
				}
				out = append(out, info{g, last.Number, last.Date, date, closed})
			}
		}
		return out, nil
	}))

	m.HandleFunc("GET /api/stats", s.auth(false, func(_ http.ResponseWriter, r *http.Request, _ User) (any, error) {
		g, draws, err := s.history(r.URL.Query().Get("game"))
		if err != nil {
			return nil, err
		}
		return struct {
			loto.Stats
			Rules loto.Rules `json:"defaultRules"`
		}{loto.Analyze(g, draws), loto.DefaultRules(g)}, nil
	}))

	m.HandleFunc("POST /api/generate", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		var in struct {
			Game  string
			Rules loto.Rules
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		g, draws, err := s.history(in.Game)
		if err != nil {
			return nil, err
		}
		rules := in.Rules
		if !u.Full { // grátis: regras padrão e poucos jogos
			games := min(max(rules.Games, 1), freeGames)
			rules = loto.DefaultRules(g)
			rules.Games = games
		}
		s.heavy <- struct{}{}
		defer func() { <-s.heavy }()
		state := loto.StateOf(g, draws)
		res, err := loto.Generate(g, &state, rules, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
		if err != nil {
			return nil, err
		}
		games := [][]int{}
		for _, x := range res.Games {
			games = append(games, g.Numbers(x))
		}
		return map[string]any{"games": games, "conflicts": res.Conflicts, "chances": loto.Coverage(g, res.Games, 200_000)}, nil
	}))

	m.HandleFunc("POST /api/backtest", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		if !u.Full {
			return nil, errors.New("o teste no histórico faz parte do plano completo")
		}
		var in struct {
			Game  string
			Rules loto.Rules
			Last  int
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if in.Last < 1 || in.Last > 5000 || in.Rules.Games > 20 {
			return nil, errors.New("teste até 5000 concursos com até 20 jogos")
		}
		g, draws, err := s.history(in.Game)
		if err != nil {
			return nil, err
		}
		s.heavy <- struct{}{}
		defer func() { <-s.heavy }()
		return loto.RunBacktest(g, draws, in.Rules, in.Last)
	}))

	m.HandleFunc("GET /api/bets", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		g, err := loto.Find(r.URL.Query().Get("game"))
		if err != nil {
			return nil, err
		}
		bets, err := s.store.Bets(u.ID, g)
		if err != nil || u.Full {
			return bets, err
		}
		// Grátis: jogos pendentes e só o último concurso conferido (a lista vem do mais novo).
		visible, latest := []Bet{}, 0
		for _, b := range bets {
			if b.Drawn && latest == 0 {
				latest = b.Contest
			}
			if !b.Drawn || b.Contest == latest {
				visible = append(visible, b)
			}
		}
		return visible, nil
	}))
	m.HandleFunc("POST /api/bets", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		var in struct {
			Game    string
			Contest int
			Games   [][]int
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		g, err := loto.Find(in.Game)
		if err != nil {
			return nil, err
		}
		last, err := s.store.LastNumber(g)
		if err != nil {
			return nil, err
		}
		if in.Contest <= last || in.Contest > last+50 {
			return nil, errors.New("escolha um concurso que ainda não foi sorteado")
		}
		if len(in.Games) < 1 || len(in.Games) > loto.MaxGames {
			return nil, errors.New("envie de 1 a 50 jogos")
		}
		limit := 0
		if !u.Full {
			if limit = freeGames; in.Contest != last+1 {
				return nil, errors.New("no plano grátis, salve apenas para o próximo concurso")
			}
		}
		date, closed, err := s.closing(g, in.Contest)
		if err != nil {
			return nil, err
		}
		if closed {
			return nil, fmt.Errorf("o concurso %d (sorteio em %s) já não aceita jogos; aguarde o resultado ou escolha um concurso posterior", in.Contest, date)
		}
		return ok, s.store.SaveBets(u.ID, g, in.Contest, in.Games, limit)
	}))
	m.HandleFunc("DELETE /api/bets/{id}", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return nil, errors.New("jogo inválido")
		}
		return ok, s.store.DeleteBet(u.ID, id)
	}))

	m.HandleFunc("GET /api/profile", s.auth(false, func(_ http.ResponseWriter, _ *http.Request, u User) (any, error) {
		return s.store.Profile(u.ID)
	}))
	m.HandleFunc("POST /api/profile", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		var p Profile
		if err := decode(r, &p); err != nil {
			return nil, err
		}
		return ok, s.store.SaveProfile(u, p, s.now())
	}))
	m.HandleFunc("GET /api/photo", func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			fail(w, http.StatusUnauthorized, "faça login")
			return
		}
		u, valid := s.store.SessionUser(c.Value)
		if !valid {
			fail(w, http.StatusUnauthorized, "faça login")
			return
		}
		data, err := s.store.Photo(u.ID) // cada um só vê a própria foto
		if err != nil {
			fail(w, http.StatusNotFound, "sem foto")
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Write(data)
	})
	m.HandleFunc("PUT /api/photo", s.auth(false, func(w http.ResponseWriter, r *http.Request, u User) (any, error) {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPhotoBytes))
		if err != nil {
			return nil, errors.New("envie uma foto JPG ou PNG de até 2 MB")
		}
		s.heavy <- struct{}{}
		defer func() { <-s.heavy }()
		return ok, s.store.SetPhoto(u.ID, data)
	}))
	m.HandleFunc("DELETE /api/photo", s.auth(false, func(_ http.ResponseWriter, _ *http.Request, u User) (any, error) {
		return ok, s.store.DeletePhoto(u.ID)
	}))
	m.HandleFunc("POST /api/users/{id}/unblock", s.auth(true, func(_ http.ResponseWriter, r *http.Request, _ User) (any, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return nil, errors.New("usuário inválido")
		}
		return ok, s.store.SetBlocked(id, false)
	}))

	m.HandleFunc("POST /api/bets/{id}/private", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return nil, errors.New("jogo inválido")
		}
		var in struct{ Private bool }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return ok, s.store.SetPrivate(u.ID, id, in.Private)
	}))
	// O mural é público: com sessão, só muda a marcação dos jogos da própria pessoa.
	m.HandleFunc("GET /api/wall", func(w http.ResponseWriter, r *http.Request) {
		var viewer int64
		if c, err := r.Cookie(cookieName); err == nil {
			if u, valid := s.store.SessionUser(c.Value); valid {
				viewer = u.ID
			}
		}
		posts, err := s.Wall(viewer)
		if err != nil {
			log.Printf("mural: %v", err)
			fail(w, http.StatusInternalServerError, "não foi possível abrir o mural")
			return
		}
		reply(w, http.StatusOK, posts)
	})
	m.HandleFunc("GET /api/wall/{id}/photo", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			fail(w, http.StatusNotFound, "sem foto")
			return
		}
		data, err := s.store.AuthorPhoto(id)
		if err != nil {
			fail(w, http.StatusNotFound, "sem foto")
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Write(data)
	})
	m.HandleFunc("DELETE /api/wall/{id}", s.auth(true, func(_ http.ResponseWriter, r *http.Request, _ User) (any, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return nil, errors.New("jogo inválido")
		}
		return ok, s.store.HidePost(id)
	}))
	m.HandleFunc("POST /api/wall/{id}/react", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return nil, errNoPost
		}
		var in struct {
			Kind string
			On   bool
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return ok, s.React(u.ID, id, in.Kind, in.On)
	}))
	m.HandleFunc("POST /api/wall/settings", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		var in struct{ Mode, Nickname string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return ok, s.store.SetWall(u.ID, in.Mode, in.Nickname)
	}))

	m.HandleFunc("GET /api/summary", s.auth(false, func(_ http.ResponseWriter, _ *http.Request, u User) (any, error) {
		return s.store.Summary(u.ID)
	}))
	m.HandleFunc("POST /api/seen", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		var in struct {
			Game    string
			Contest int
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		g, err := loto.Find(in.Game)
		if err != nil {
			return nil, err
		}
		return ok, s.store.MarkSeen(u.ID, g, in.Contest)
	}))
	m.HandleFunc("POST /api/notify", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		var in struct{ Enabled bool }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return ok, s.store.SetNotify(u.ID, in.Enabled)
	}))
	m.HandleFunc("POST /api/warning/hide", s.auth(false, func(_ http.ResponseWriter, _ *http.Request, u User) (any, error) {
		return ok, s.store.HideWarning(u.ID, s.now().Add(warningPause))
	}))

	m.HandleFunc("GET /api/users", s.auth(true, func(http.ResponseWriter, *http.Request, User) (any, error) {
		return s.store.Users()
	}))
	m.HandleFunc("POST /api/users", s.auth(true, func(_ http.ResponseWriter, r *http.Request, _ User) (any, error) {
		var in struct{ Username, Password string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return ok, s.store.CreateUser(in.Username, in.Password, false)
	}))
	m.HandleFunc("POST /api/users/{id}/password", s.auth(true, func(_ http.ResponseWriter, r *http.Request, _ User) (any, error) {
		var in struct{ Password string }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return nil, errors.New("usuário inválido")
		}
		return ok, s.store.SetPassword(id, in.Password)
	}))

	m.HandleFunc("POST /api/users/{id}/plan", s.auth(true, func(_ http.ResponseWriter, r *http.Request, _ User) (any, error) {
		var in struct{ Days int }
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || in.Days < 0 || in.Days > 366 {
			return nil, errors.New("pedido inválido")
		}
		return ok, s.store.AddDays(id, in.Days)
	}))
	m.HandleFunc("DELETE /api/users/{id}", s.auth(true, func(_ http.ResponseWriter, r *http.Request, _ User) (any, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return nil, errors.New("usuário inválido")
		}
		return ok, s.store.DeleteUser(id)
	}))

	m.HandleFunc("POST /api/draws", s.auth(true, func(_ http.ResponseWriter, r *http.Request, _ User) (any, error) {
		var in struct {
			Game   string
			Number int
			Date   string
			Sets   [][]int
			Prizes []map[int]float64
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		g, err := loto.Find(in.Game)
		if err != nil {
			return nil, err
		}
		last, err := s.store.LastNumber(g)
		if err != nil {
			return nil, err
		}
		if in.Number > last+1 {
			return nil, errors.New("há concursos faltando antes desse")
		}
		if err := s.store.SaveResults(g, []Result{{in.Number, in.Date, record{in.Sets, in.Prizes}}}); err != nil {
			return nil, err
		}
		go s.Notify()
		return ok, nil
	}))
	m.HandleFunc("POST /api/draws/sync", s.auth(true, func(_ http.ResponseWriter, r *http.Request, _ User) (any, error) {
		g, err := loto.Find(r.URL.Query().Get("game"))
		if err != nil {
			return nil, err
		}
		n, err := s.store.Sync(r.Context(), g)
		if err != nil {
			log.Printf("sincronização de %s: %v", g.ID, err)
			return nil, errors.New("não consegui buscar na Caixa; tente depois ou digite o resultado")
		}
		go s.Notify()
		return map[string]int{"added": n}, nil
	}))
	m.HandleFunc("POST /api/draws/import", s.auth(true, func(w http.ResponseWriter, r *http.Request, _ User) (any, error) {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 10<<20))
		if err != nil {
			return nil, errors.New("arquivo grande demais (máximo 10 MB)")
		}
		results, err := ParseXLSX(data)
		if err != nil {
			return nil, err
		}
		if err := s.store.SaveResults(loto.Games[0], results); err != nil {
			return nil, err
		}
		go s.Notify()
		return map[string]int{"imported": len(results)}, nil
	}))

	m.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) { fail(w, http.StatusNotFound, "rota inexistente") })
	m.Handle("/", http.FileServerFS(s.static))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'")
		// Bloqueia envios vindos de outros sites.
		if origin := r.Header.Get("Origin"); r.Method != http.MethodGet && origin != "" &&
			!strings.HasSuffix(origin, "://"+r.Host) {
			fail(w, http.StatusForbidden, "origem não permitida")
			return
		}
		m.ServeHTTP(w, r)
	})
}
