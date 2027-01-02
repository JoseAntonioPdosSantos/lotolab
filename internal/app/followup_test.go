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

func TestClosesAt(t *testing.T) {
	for date, want := range map[string]string{
		"08/01/2027": "2027-01-08T19:00:00-03:00", // sexta
		"10/01/2027": "2027-01-09T22:00:00-03:00", // domingo fecha no sábado
	} {
		got, err := closesAt(date, 19)
		if err != nil || got.Format(time.RFC3339) != want {
			t.Fatalf("%s: %v %v", date, got, err)
		}
	}
}

func TestClosingSummaryWarningAndNotice(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Seed(data.History); err != nil {
		t.Fatal(err)
	}
	id, err := store.Register("joana", "joana@example.com", "senha-segura")
	if err != nil {
		t.Fatal(err)
	}
	var sent []string
	server := NewServer(store, fstest.MapFS{}, Options{Mail: func(to, subject, body string) error {
		sent = append(sent, to+"|"+subject+"|"+body)
		return nil
	}})
	now := time.Date(2027, 1, 8, 18, 59, 0, 0, brasilia)
	server.now = func() time.Time { return now }
	srv := httptest.NewServer(server.Handler())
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
	call("POST", "/api/login", `{"username":"joana","password":"senha-segura"}`)

	lf := loto.Games[0]
	last, _ := store.LastNumber(lf)
	next := last + 1
	if err := store.SetSchedule(lf, next, "08/01/2027"); err != nil {
		t.Fatal(err)
	}
	save := func() (int, string) {
		b := `{"contest":` + strconv.Itoa(next) + `,"games":[[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15]]}`
		return call("POST", "/api/bets", b)
	}
	if code, body := save(); code != 200 {
		t.Fatalf("antes do fechamento: %d %s", code, body)
	}
	now = now.Add(time.Minute)
	if code, _ := save(); code != 400 {
		t.Fatalf("aceitou depois do fechamento: %d", code)
	}
	if _, body := call("GET", "/api/games", ""); !strings.Contains(body, `"nextClosed":true`) {
		t.Fatal("não informou o fechamento")
	}

	if err := store.SetNotify(id, true); err != nil {
		t.Fatal(err)
	}
	server.Notify()
	if len(sent) != 0 {
		t.Fatalf("avisou antes do resultado: %v", sent)
	}
	if err := store.SaveResults(lf, []Result{{next, "08/01/2027", record{[][]int{first(1)}, []map[int]float64{{15: 100}}}}}); err != nil {
		t.Fatal(err)
	}
	server.Notify()
	server.Notify()
	if len(sent) != 1 || !strings.Contains(sent[0], "joana@example.com") || !strings.Contains(sent[0], "R$ 100,00") {
		t.Fatalf("aviso: %v", sent)
	}
	if _, body := call("GET", "/api/bets", ""); !strings.Contains(body, `"draw":[[1,2,3`) || !strings.Contains(body, `"date":"08/01/2027"`) {
		t.Fatalf("sem o sorteio: %s", body)
	}
	if _, body := call("GET", "/api/summary", ""); !strings.Contains(body, `"fresh":true`) || !strings.Contains(body, `"won":1`) {
		t.Fatalf("resumo: %s", body)
	}
	call("POST", "/api/seen", `{"game":"lotofacil","contest":`+strconv.Itoa(next)+`}`)
	if _, body := call("GET", "/api/summary", ""); !strings.Contains(body, `"fresh":false`) {
		t.Fatalf("resumo visto: %s", body)
	}
	call("POST", "/api/warning/hide", "")
	if _, body := call("GET", "/api/me", ""); !strings.Contains(body, `"hideWarning":true`) {
		t.Fatalf("aviso não dispensado: %s", body)
	}
	if err := store.HideWarning(id, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, body := call("GET", "/api/me", ""); !strings.Contains(body, `"hideWarning":false`) {
		t.Fatalf("aviso não voltou: %s", body)
	}
}
