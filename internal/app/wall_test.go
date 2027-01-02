package app

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JoseAntonioPdosSantos/lotolab/data"
	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

func TestWall(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Seed(data.History); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewServer(store, fstest.MapFS{}, Options{}).Handler())
	defer srv.Close()

	// visitor devolve um navegador; com name, já logado.
	visitor := func(name string) (int64, func(method, path, body string) (int, string)) {
		var id int64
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
		if name != "" {
			if id, err = store.Register(name, name+"@example.com", "senha-segura"); err != nil {
				t.Fatal(err)
			}
			call("POST", "/api/login", `{"username":"`+name+`","password":"senha-segura"}`)
		}
		return id, call
	}
	ana, asAna := visitor("ana")
	_, asBia := visitor("bia")
	_, asGuest := visitor("")

	lf := loto.Games[0]
	last, _ := store.LastNumber(lf)
	if err := store.SaveBets(ana, lf, last+1, [][]int{first(1), first(11)}, 0); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveResults(lf, []Result{{last + 1, "31/12/2099", record{[][]int{first(1)}, []map[int]float64{{15: 100}}}}}); err != nil {
		t.Fatal(err)
	}
	wall := func() string {
		code, body := asGuest("GET", "/api/wall", "")
		if code != 200 {
			t.Fatalf("visitante sem acesso: %d", code)
		}
		return strings.TrimSpace(body)
	}
	settings := func(call func(string, string, string) (int, string), body string) int {
		code, _ := call("POST", "/api/wall/settings", body)
		return code
	}

	if wall() != "[]" {
		t.Fatalf("publicou sem a pessoa aceitar: %s", wall())
	}
	if code := settings(asAna, `{"mode":"nick"}`); code != 400 {
		t.Fatalf("aceitou apelido vazio: %d", code)
	}
	if code := settings(asAna, `{"mode":"nick","nickname":"Bia"}`); code != 400 {
		t.Fatalf("aceitou o nome de outra pessoa: %d", code)
	}
	if code := settings(asAna, `{"mode":"anon","nickname":"Sortuda"}`); code != 200 {
		t.Fatalf("anônimo: %d", code)
	}
	body := wall()
	for _, want := range []string{`"author":""`, `"hits":15`, `"mine":false`, `"checked":2`, `"prized":1`, `"savedAt":`} {
		if !strings.Contains(body, want) {
			t.Fatalf("faltou %s em %s", want, body)
		}
	}
	if strings.Contains(body, "Sortuda") || strings.Contains(body, "ana") || strings.Contains(body, `"prize"`) {
		t.Fatalf("expôs o autor anônimo ou o valor: %s", body)
	}
	if code := settings(asBia, `{"mode":"nick","nickname":"sortuda"}`); code != 400 {
		t.Fatalf("aceitou apelido repetido: %d", code)
	}
	settings(asAna, `{"mode":"nick","nickname":"Sortuda"}`)
	if !strings.Contains(wall(), `"author":"Sortuda"`) {
		t.Fatalf("não mostrou o apelido: %s", wall())
	}

	bets, _ := store.Bets(ana, lf)
	ids := []string{strconv.FormatInt(bets[0].ID, 10), strconv.FormatInt(bets[1].ID, 10)}
	if code, _ := asBia("POST", "/api/bets/"+ids[0]+"/private", `{"private":true}`); code != 400 {
		t.Fatalf("mexeu no jogo de outra pessoa: %d", code)
	}
	asAna("POST", "/api/bets/"+ids[0]+"/private", `{"private":true}`)
	if strings.Contains(wall(), `"hits":15`) {
		t.Fatalf("jogo privado apareceu: %s", wall())
	}
	asAna("POST", "/api/bets/"+ids[0]+"/private", `{"private":false}`)

	if code, _ := asBia("DELETE", "/api/wall/"+ids[0], ""); code != 403 {
		t.Fatalf("usuário comum moderou o mural: %d", code)
	}
	if err := store.HidePost(bets[0].ID); err != nil {
		t.Fatal(err)
	}
	asAna("POST", "/api/bets/"+ids[0]+"/private", `{"private":false}`)
	if strings.Contains(wall(), `"hits":15`) {
		t.Fatal("jogo removido pela moderação voltou")
	}

	// Jogo registrado depois do sorteio não aparece.
	if err := store.savedAt(bets[1].ID, time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if wall() != "[]" {
		t.Fatalf("mostrou jogo salvo depois do sorteio: %s", wall())
	}
	settings(asAna, `{"mode":"off"}`)
	if wall() != "[]" {
		t.Fatalf("continuou publicando: %s", wall())
	}
}

// savedAt simula um jogo gravado em outro momento.
func (s *Store) savedAt(ticket int64, when time.Time) error {
	_, err := s.db.Exec("UPDATE tickets SET created=? WHERE id=?", when.Unix(), ticket)
	return err
}
