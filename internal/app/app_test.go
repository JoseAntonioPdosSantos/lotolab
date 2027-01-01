package app

import (
	"database/sql"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JoseAntonioPdosSantos/lotolab/data"
	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

func TestBetIsCheckedWhenResultArrives(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Seed(data.Results); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateUser("maria", "senha-segura", false); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewServer(store, fstest.MapFS{}, Options{}).Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	call := func(method, path, body string) int {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	if code := call("GET", "/api/bets", ""); code != 401 {
		t.Fatalf("sem login: %d", code)
	}
	if code := call("POST", "/api/login", `{"username":"maria","password":"errada"}`); code != 401 {
		t.Fatalf("senha errada: %d", code)
	}
	if code := call("POST", "/api/login", `{"username":"maria","password":"senha-segura"}`); code != 200 {
		t.Fatalf("login: %d", code)
	}
	if code := call("GET", "/api/users", ""); code != 403 {
		t.Fatalf("usuário comum acessou a administração: %d", code)
	}
	last, _ := store.LastNumber()
	game := `[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15]`
	if code := call("POST", "/api/bets", `{"contest":1,"games":[`+game+`]}`); code != 400 {
		t.Fatalf("aceitou concurso já sorteado: %d", code)
	}
	user, _ := store.Authenticate("maria", "senha-segura")
	if err := store.SaveBets(user.ID, last+1, []loto.Mask{1<<15 - 1}, 0); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDraws([]loto.Draw{{Number: last + 1, Mask: 1<<15 - 1, Prize15: 100}}); err != nil {
		t.Fatal(err)
	}
	bets, err := store.Bets(user.ID)
	if err != nil || len(bets) != 1 || bets[0].Hits != 15 || bets[0].Prize != 100 {
		t.Fatalf("conferência: %+v %v", bets, err)
	}
	if store.DeleteBet(user.ID, bets[0].ID) == nil {
		t.Fatal("apagou jogo já conferido")
	}
}

func TestSignupAndPlans(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	old, err := sql.Open("sqlite", path) // banco criado pela versão anterior
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(schema + ";INSERT INTO users(username,hash,admin) VALUES('antigo','x',1)"); err != nil {
		t.Fatal(err)
	}
	old.Close()
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if users, err := store.Users(); err != nil || len(users) != 1 || !users[0].Full {
		t.Fatalf("migração: %+v %v", users, err)
	}
	if err := store.Seed(data.Results); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewServer(store, fstest.MapFS{}, Options{Signup: true}).Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	account := `{"username":"joana","email":"Joana@example.com","password":"senha-segura","accept":true}`
	if code, body := call("POST", "/api/signup", account); code != 200 {
		t.Fatalf("cadastro: %d %s", code, body)
	}
	if code, _ := call("POST", "/api/signup", account); code != 400 {
		t.Fatalf("aceitou cadastro repetido: %d", code)
	}
	user, valid := store.Authenticate("joana@example.com", "senha-segura")
	if !valid || user.Full || user.Admin {
		t.Fatalf("conta nova: %+v %v", user, valid)
	}
	if _, body := call("POST", "/api/generate", `{"games":20}`); strings.Count(body, "[") != 1+freeGames {
		t.Fatalf("grátis gerou além do limite: %s", body)
	}
	if code, _ := call("POST", "/api/backtest", `{"last":10}`); code != 400 {
		t.Fatalf("grátis usou o teste: %d", code)
	}
	last, _ := store.LastNumber()
	four := []loto.Mask{1<<15 - 1, (1<<15 - 1) << 1, (1<<15 - 1) << 2, (1<<15 - 1) << 3}
	if store.SaveBets(user.ID, last+1, four, freeGames) == nil {
		t.Fatal("passou do limite de jogos")
	}
	if err := store.AddDays(user.ID, 30); err != nil {
		t.Fatal(err)
	}
	if code, body := call("POST", "/api/backtest", `{"last":10,"rules":{"games":2}}`); code != 200 {
		t.Fatalf("completo sem teste: %d %s", code, body)
	}
	if err := store.DeleteUser(user.ID); err != nil {
		t.Fatal(err)
	}
	if code, _ := call("GET", "/api/me", ""); code != 401 {
		t.Fatalf("sessão de conta apagada: %d", code)
	}
}
