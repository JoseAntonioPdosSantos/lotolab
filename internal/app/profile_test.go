package app

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestUnderage(t *testing.T) {
	now := time.Date(2027, 1, 1, 15, 0, 0, 0, brasilia)
	for birth, want := range map[string]bool{"2009-01-01": false, "2009-01-02": true, "1980-05-05": false} {
		d, _ := time.Parse("2006-01-02", birth)
		if underage(d, now) != want {
			t.Fatalf("%s: esperava %v", birth, want)
		}
	}
}

func TestAdultSignupProfileAndPhoto(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv := httptest.NewServer(NewServer(store, fstest.MapFS{}, Options{Signup: true}).Handler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	call := func(method, path, body string) (int, []byte) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, b
	}
	account := `{"username":"joana","email":"j@example.com","password":"senha-segura","accept":true`
	if code, _ := call("POST", "/api/signup", account+`}`); code != 400 {
		t.Fatalf("cadastrou sem confirmar a idade: %d", code)
	}
	if code, body := call("POST", "/api/signup", account+`,"adult":true}`); code != 200 {
		t.Fatalf("cadastro: %d %s", code, body)
	}
	if code, body := call("POST", "/api/profile", `{"fullName":" Joana ","birth":"1990-02-03","phone":"(11) 91234-5678","city":"Santos"}`); code != 200 {
		t.Fatalf("perfil: %d %s", code, body)
	}
	if _, body := call("GET", "/api/profile", ""); !strings.Contains(string(body), `"fullName":"Joana"`) {
		t.Fatalf("perfil não gravado: %s", body)
	}
	if code, _ := call("POST", "/api/profile", `{"phone":"abc"}`); code != 400 {
		t.Fatalf("aceitou telefone inválido: %d", code)
	}

	if code, _ := call("GET", "/api/photo", ""); code != 404 {
		t.Fatalf("foto inexistente: %d", code)
	}
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 600, 300)))
	if code, body := call("PUT", "/api/photo", buf.String()); code != 200 {
		t.Fatalf("foto: %d %s", code, body)
	}
	_, photo := call("GET", "/api/photo", "")
	config, format, err := image.DecodeConfig(bytes.NewReader(photo))
	if err != nil || format != "jpeg" || config.Width != photoSide || config.Height != photoSide {
		t.Fatalf("foto gravada: %s %+v %v", format, config, err)
	}
	if code, _ := call("PUT", "/api/photo", "<svg onload=alert(1)>"); code != 400 {
		t.Fatalf("aceitou arquivo que não é foto: %d", code)
	}

	// Data de menor bloqueia a conta, encerra a sessão e impede o login.
	if code, _ := call("POST", "/api/profile", `{"birth":"2020-01-01"}`); code != 400 {
		t.Fatalf("aceitou menor: %d", code)
	}
	if code, _ := call("GET", "/api/me", ""); code != 401 {
		t.Fatalf("sessão de menor continuou: %d", code)
	}
	login := `{"username":"joana","password":"senha-segura"}`
	if code, _ := call("POST", "/api/login", login); code != 401 {
		t.Fatalf("conta bloqueada entrou: %d", code)
	}
	users, _ := store.Users()
	if err := store.SetBlocked(users[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if code, _ := call("POST", "/api/login", login); code != 200 {
		t.Fatalf("conta liberada não entrou: %d", code)
	}
}
