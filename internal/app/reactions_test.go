package app

import (
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/JoseAntonioPdosSantos/lotolab/data"
	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

func TestReactions(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Seed(data.History); err != nil {
		t.Fatal(err)
	}
	server := NewServer(store, fstest.MapFS{}, Options{})
	ana, _ := store.Register("ana", "ana@example.com", "senha-segura")
	bia, _ := store.Register("bia", "bia@example.com", "senha-segura")
	lf := loto.Games[0]
	last, _ := store.LastNumber(lf)
	if err := store.SaveBets(ana, lf, last+1, [][]int{first(1)}, 0); err != nil {
		t.Fatal(err)
	}
	bets, _ := store.Bets(ana, lf)
	id := bets[0].ID
	if server.React(bia, id, "sorte", true) == nil {
		t.Fatal("reagiu a jogo que não está no mural")
	}
	if err := store.SaveResults(lf, []Result{{last + 1, "31/12/2099", record{[][]int{first(1)}, []map[int]float64{{}}}}}); err != nil {
		t.Fatal(err)
	}
	if server.React(bia, id, "sorte", true) == nil {
		t.Fatal("reagiu a jogo de quem não publica")
	}
	if err := store.SetWall(ana, wallAnonymous, ""); err != nil {
		t.Fatal(err)
	}
	if server.React(ana, id, "sorte", true) == nil {
		t.Fatal("reagiu ao próprio jogo")
	}
	if server.React(bia, id, "xingar", true) == nil {
		t.Fatal("aceitou reação desconhecida")
	}
	for range 2 { // repetir não conta duas vezes
		if err := server.React(bia, id, "sorte", true); err != nil {
			t.Fatal(err)
		}
	}
	posts, err := server.Wall(bia)
	if err != nil || len(posts) != 1 || posts[0].Reactions["sorte"] != 1 || len(posts[0].Reacted) != 1 {
		t.Fatalf("reação: %+v %v", posts, err)
	}
	if guest, _ := server.Wall(0); guest[0].Reactions["sorte"] != 1 || len(guest[0].Reacted) != 0 {
		t.Fatalf("visitante: %+v", guest)
	}
	if err := server.React(bia, id, "sorte", false); err != nil {
		t.Fatal(err)
	}
	if posts, _ = server.Wall(bia); posts[0].Reactions["sorte"] != 0 {
		t.Fatalf("não desmarcou: %+v", posts)
	}
	server.React(bia, id, "quase", true)
	if err := store.DeleteUser(bia); err != nil {
		t.Fatal(err)
	}
	if posts, _ = server.Wall(0); len(posts[0].Reactions) != 0 {
		t.Fatalf("reação de conta apagada ficou: %+v", posts[0].Reactions)
	}
}
