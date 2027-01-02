// Comando lotolab: análises, gerador e conferência de jogos.
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/JoseAntonioPdosSantos/lotolab/data"
	"github.com/JoseAntonioPdosSantos/lotolab/internal/app"
	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
	"github.com/JoseAntonioPdosSantos/lotolab/web"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	path := env("DB_PATH", "lotolab.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		log.Fatal(err)
	}
	store, err := app.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	if err := store.Seed(data.History); err != nil {
		log.Fatal(err)
	}
	ensureAdmin(store)

	static, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatal(err)
	}
	var sender app.MailSender
	if url := os.Getenv("SMTP_URL"); url != "" {
		if sender, err = app.SMTPSender(url, os.Getenv("MAIL_FROM")); err != nil {
			log.Fatal(err)
		}
	}
	cutoff, err := strconv.Atoi(env("CUTOFF_HOUR", "19"))
	if err != nil || cutoff < 1 || cutoff > 23 {
		log.Fatal("CUTOFF_HOUR deve ser uma hora de 1 a 23")
	}
	api := app.NewServer(store, static, app.Options{
		SecureCookie: env("SECURE_COOKIE", "false") == "true",
		Signup:       env("SIGNUP", "true") == "true",
		TrustProxy:   env("TRUST_PROXY", "false") == "true",
		Price:        env("PRICE", "R$ 9,90"),
		PixKey:       os.Getenv("PIX_KEY"),
		Contact:      os.Getenv("CONTACT"),
		CutoffHour:   cutoff,
		Mail:         sender,
	})

	if env("AUTO_SYNC", "true") == "true" {
		go func() {
			for {
				for _, g := range loto.Games {
					n, err := store.Sync(context.Background(), g)
					if err != nil {
						log.Printf("sincronização de %s: %v", g.Name, err)
					} else if n > 0 {
						log.Printf("%s: %d concurso(s) novo(s)", g.Name, n)
					}
				}
				api.Notify()
				time.Sleep(time.Hour)
			}
		}()
	}

	addr := env("ADDR", "127.0.0.1:2000")
	server := &http.Server{
		Addr:              addr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      5 * time.Minute,
	}
	log.Printf("lotolab em http://%s", addr)
	log.Fatal(server.ListenAndServe())
}

// ensureAdmin cria o primeiro administrador.
func ensureAdmin(store *app.Store) {
	users, err := store.Users()
	if err != nil {
		log.Fatal(err)
	}
	if len(users) > 0 {
		return
	}
	name, password := env("ADMIN_USER", "admin"), os.Getenv("ADMIN_PASSWORD")
	generated := password == ""
	if generated {
		b := make([]byte, 12)
		if _, err := rand.Read(b); err != nil {
			log.Fatal(err)
		}
		password = base64.RawURLEncoding.EncodeToString(b)
	}
	if err := store.CreateUser(name, password, true); err != nil {
		log.Fatalf("criando administrador: %v", err)
	}
	if generated {
		log.Printf("PRIMEIRO ACESSO  usuário: %s  senha: %s  (troque depois de entrar)", name, password)
	}
}
