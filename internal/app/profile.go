package app

// Dados que o próprio usuário informa depois do cadastro, e a foto.

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	photoSide      = 256
	maxPhotoBytes  = 2 << 20
	maxPhotoPixels = 25_000_000
	adultAge       = 18
)

// Profile é opcional: todos os campos podem ficar vazios.
type Profile struct {
	FullName string `json:"fullName"`
	Birth    string `json:"birth"` // aaaa-mm-dd
	Phone    string `json:"phone"`
	City     string `json:"city"`
}

var (
	errUnderage = errors.New("o lotolab é só para maiores de 18 anos; esta conta foi bloqueada")
	phoneRule   = regexp.MustCompile(`^[0-9 ()+-]{8,20}$`)
)

// underage informa se quem nasceu em birth ainda não completou 18 anos em now.
func underage(birth, now time.Time) bool {
	y, m, d := now.In(brasilia).Date()
	return birth.After(time.Date(y-adultAge, m, d, 0, 0, 0, 0, time.UTC))
}

func (p *Profile) validate(now time.Time) error {
	p.FullName, p.City, p.Phone = strings.TrimSpace(p.FullName), strings.TrimSpace(p.City), strings.TrimSpace(p.Phone)
	if utf8.RuneCountInString(p.FullName) > 100 || utf8.RuneCountInString(p.City) > 80 {
		return errors.New("nome ou cidade grande demais")
	}
	if p.Phone != "" && !phoneRule.MatchString(p.Phone) {
		return errors.New("informe o telefone com DDD, só com números")
	}
	if p.Birth != "" {
		d, err := time.Parse("2006-01-02", p.Birth)
		if err != nil || d.Year() < 1900 || d.After(now) {
			return errors.New("data de nascimento inválida")
		}
	}
	return nil
}

func (s *Store) Profile(userID int64) (p Profile, err error) {
	err = s.db.QueryRow("SELECT full_name,birth,phone,city FROM users WHERE id=?", userID).
		Scan(&p.FullName, &p.Birth, &p.Phone, &p.City)
	return
}

// SaveProfile grava os dados. Data de nascimento de menor bloqueia a conta (menos a do administrador).
func (s *Store) SaveProfile(u User, p Profile, now time.Time) error {
	if err := p.validate(now); err != nil {
		return err
	}
	if d, err := time.Parse("2006-01-02", p.Birth); err == nil && underage(d, now) {
		if u.Admin {
			return errors.New("o lotolab é só para maiores de 18 anos")
		}
		if err := s.SetBlocked(u.ID, true); err != nil {
			return err
		}
		return errUnderage
	}
	_, err := s.db.Exec("UPDATE users SET full_name=?,birth=?,phone=?,city=? WHERE id=?",
		p.FullName, p.Birth, p.Phone, p.City, u.ID)
	return err
}

// SetBlocked bloqueia ou libera uma conta comum. Bloquear encerra as sessões.
func (s *Store) SetBlocked(userID int64, blocked bool) error {
	if _, err := s.db.Exec("UPDATE users SET blocked=? WHERE id=? AND admin=0", blocked, userID); err != nil {
		return err
	}
	if !blocked {
		return nil
	}
	_, err := s.db.Exec("DELETE FROM sessions WHERE user_id=?", userID)
	return err
}

// squarePhoto recorta o centro, reduz e grava de novo em JPEG, o que descarta os metadados do arquivo.
func squarePhoto(data []byte) ([]byte, error) {
	invalid := errors.New("envie uma foto JPG ou PNG de até 2 MB")
	if len(data) > maxPhotoBytes {
		return nil, invalid
	}
	// Confere as dimensões antes de abrir a imagem inteira na memória.
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || config.Width < 1 || config.Height < 1 ||
		config.Width > maxPhotoPixels/config.Height {
		return nil, invalid
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, invalid
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	out := image.NewRGBA(image.Rect(0, 0, photoSide, photoSide))
	for y := range photoSide {
		for x := range photoSide {
			r, g, bl, a := src.At(x0+x*side/photoSide, y0+y*side/photoSide).RGBA()
			white := 0xffff - a // transparência vira branco
			out.Set(x, y, color.RGBA64{uint16(r + white), uint16(g + white), uint16(bl + white), 0xffff})
		}
	}
	var buf bytes.Buffer
	err = jpeg.Encode(&buf, out, &jpeg.Options{Quality: 85})
	return buf.Bytes(), err
}

func (s *Store) SetPhoto(userID int64, data []byte) error {
	jpg, err := squarePhoto(data)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO photos(user_id,data,updated) VALUES(?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET data=excluded.data, updated=excluded.updated`, userID, jpg, time.Now().UnixNano())
	return err
}

func (s *Store) Photo(userID int64) (data []byte, err error) {
	err = s.db.QueryRow("SELECT data FROM photos WHERE user_id=?", userID).Scan(&data)
	return
}

func (s *Store) DeletePhoto(userID int64) error {
	_, err := s.db.Exec("DELETE FROM photos WHERE user_id=?", userID)
	return err
}
