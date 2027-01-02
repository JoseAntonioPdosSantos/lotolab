package app

import (
	"bufio"
	"net"
	"strings"
	"testing"
)

func TestSMTPSender(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	got := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r, all, data := bufio.NewReader(c), "", false
		c.Write([]byte("220 teste\r\n"))
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			all += line
			switch {
			case data && line != ".\r\n":
			case data:
				data = false
				c.Write([]byte("250 ok\r\n"))
			case line == "DATA\r\n":
				data = true
				c.Write([]byte("354 envie\r\n"))
			case line == "QUIT\r\n":
				c.Write([]byte("221 tchau\r\n"))
				got <- all
				return
			default:
				c.Write([]byte("250 ok\r\n"))
			}
		}
	}()

	send, err := SMTPSender("smtp://"+l.Addr().String(), "lotolab <avisos@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	if err := send("joana@example.com", "Lotofácil 1: conferidos", "linha 1\nlinha 2"); err != nil {
		t.Fatal(err)
	}
	msg := <-got
	for _, want := range []string{"MAIL FROM:<avisos@example.com>", "RCPT TO:<joana@example.com>", "Subject: =?utf-8?q?", "linha 1\r\nlinha 2"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("faltou %q em:\n%s", want, msg)
		}
	}
	if _, err := SMTPSender("http://servidor:25", "a@example.com"); err == nil {
		t.Fatal("aceitou endereço inválido")
	}
}
