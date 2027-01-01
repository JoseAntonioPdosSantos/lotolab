package app

import (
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
	srv := httptest.NewServer(NewServer(store, fstest.MapFS{}, false).Handler())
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
	if err := store.SaveBets(user.ID, last+1, []loto.Mask{1<<15 - 1}); err != nil {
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
