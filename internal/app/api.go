package app

import (
	"encoding/json"
	"errors"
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
}

type Server struct {
	store  *Store
	opt    Options
	static fs.FS

	mu    sync.Mutex
	fails map[string]attempt
	heavy chan struct{} // limita cálculos pesados simultâneos
}

type attempt struct {
	count int
	until time.Time
}

func NewServer(store *Store, static fs.FS, opt Options) *Server {
	return &Server{store: store, static: static, opt: opt,
		fails: map[string]attempt{}, heavy: make(chan struct{}, 2)}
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
		Accept                    bool
	}
	if err := decode(r, &in); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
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

// Handler monta as rotas da API e entrega a interface.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /api/login", s.login)
	m.HandleFunc("POST /api/signup", s.signup)
	m.HandleFunc("GET /api/config", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"signup": s.opt.Signup, "price": s.opt.Price,
			"pixKey": s.opt.PixKey, "contact": s.opt.Contact, "freeGames": freeGames})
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

	m.HandleFunc("GET /api/stats", s.auth(false, func(http.ResponseWriter, *http.Request, User) (any, error) {
		draws, err := s.store.Draws()
		if err != nil || len(draws) == 0 {
			return nil, errors.New("sem histórico")
		}
		last := draws[len(draws)-1]
		return struct {
			loto.Stats
			LastNumber int        `json:"lastNumber"`
			LastDate   string     `json:"lastDate"`
			Rules      loto.Rules `json:"defaultRules"`
		}{loto.Analyze(draws), last.Number, last.Date, loto.DefaultRules()}, nil
	}))

	m.HandleFunc("POST /api/generate", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		var rules loto.Rules
		if err := decode(r, &rules); err != nil {
			return nil, err
		}
		if !u.Full { // grátis: regras padrão e poucos jogos
			games := min(max(rules.Games, 1), freeGames)
			rules = loto.DefaultRules()
			rules.Games = games
		}
		draws, err := s.store.Draws()
		if err != nil {
			return nil, err
		}
		s.heavy <- struct{}{}
		defer func() { <-s.heavy }()
		state := loto.StateOf(draws)
		res, err := loto.Generate(&state, rules, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
		if err != nil {
			return nil, err
		}
		games := [][]int{}
		for _, g := range res.Games {
			games = append(games, g.Numbers())
		}
		p11, p12, p13 := loto.Coverage(res.Games)
		return map[string]any{"games": games, "conflicts": res.Conflicts, "p11": p11, "p12": p12, "p13": p13}, nil
	}))

	m.HandleFunc("POST /api/backtest", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		if !u.Full {
			return nil, errors.New("o teste no histórico faz parte do plano completo")
		}
		var in struct {
			Rules loto.Rules
			Last  int
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		if in.Last < 1 || in.Last > 5000 || in.Rules.Games > 20 {
			return nil, errors.New("teste até 5000 concursos com até 20 jogos")
		}
		draws, err := s.store.Draws()
		if err != nil {
			return nil, err
		}
		s.heavy <- struct{}{}
		defer func() { <-s.heavy }()
		return loto.RunBacktest(draws, in.Rules, in.Last)
	}))

	m.HandleFunc("GET /api/bets", s.auth(false, func(_ http.ResponseWriter, _ *http.Request, u User) (any, error) {
		bets, err := s.store.Bets(u.ID)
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
			Contest int
			Games   [][]int
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		last, err := s.store.LastNumber()
		if err != nil {
			return nil, err
		}
		if in.Contest <= last || in.Contest > last+50 {
			return nil, errors.New("escolha um concurso que ainda não foi sorteado")
		}
		if len(in.Games) < 1 || len(in.Games) > loto.MaxGames {
			return nil, errors.New("envie de 1 a 50 jogos")
		}
		masks := []loto.Mask{}
		for _, g := range in.Games {
			mask := loto.NewMask(g)
			if len(g) != 15 || mask.Count() != 15 {
				return nil, errors.New("cada jogo precisa de 15 dezenas diferentes")
			}
			masks = append(masks, mask)
		}
		limit := 0
		if !u.Full {
			if limit = freeGames; in.Contest != last+1 {
				return nil, errors.New("no plano grátis, salve apenas para o próximo concurso")
			}
		}
		return ok, s.store.SaveBets(u.ID, in.Contest, masks, limit)
	}))
	m.HandleFunc("DELETE /api/bets/{id}", s.auth(false, func(_ http.ResponseWriter, r *http.Request, u User) (any, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return nil, errors.New("jogo inválido")
		}
		return ok, s.store.DeleteBet(u.ID, id)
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
			Number  int
			Date    string
			Numbers []int
			Prize14 float64
			Prize15 float64
		}
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		last, err := s.store.LastNumber()
		if err != nil {
			return nil, err
		}
		if in.Number > last+1 {
			return nil, errors.New("há concursos faltando antes desse")
		}
		if len(in.Numbers) != 15 {
			return nil, errors.New("informe 15 dezenas")
		}
		return ok, s.store.SaveDraws([]loto.Draw{{Number: in.Number, Date: in.Date,
			Mask: loto.NewMask(in.Numbers), Prize14: in.Prize14, Prize15: in.Prize15}})
	}))
	m.HandleFunc("POST /api/draws/sync", s.auth(true, func(_ http.ResponseWriter, r *http.Request, _ User) (any, error) {
		n, err := s.store.Sync(r.Context())
		if err != nil {
			log.Printf("sincronização: %v", err)
			return nil, errors.New("não consegui buscar na Caixa; tente depois ou digite o resultado")
		}
		return map[string]int{"added": n}, nil
	}))
	m.HandleFunc("POST /api/draws/import", s.auth(true, func(w http.ResponseWriter, r *http.Request, _ User) (any, error) {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 10<<20))
		if err != nil {
			return nil, errors.New("arquivo grande demais (máximo 10 MB)")
		}
		draws, err := ParseXLSX(data)
		if err != nil {
			return nil, err
		}
		return map[string]int{"imported": len(draws)}, s.store.SaveDraws(draws)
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
