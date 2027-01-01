package app

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/JoseAntonioPdosSantos/lotolab/internal/loto"
)

const maxXML = 64 << 20

type sheet struct {
	Rows []struct {
		Cells []struct {
			Ref    string `xml:"r,attr"`
			Type   string `xml:"t,attr"`
			Value  string `xml:"v"`
			Inline string `xml:"is>t"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

type shared struct {
	Items []struct {
		Text string   `xml:"t"`
		Runs []string `xml:"r>t"`
	} `xml:"si"`
}

func readXML(z *zip.Reader, name string, v any) error {
	f, err := z.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return xml.NewDecoder(io.LimitReader(f, maxXML)).Decode(v)
}

func column(ref string, fallback int) int {
	n := 0
	for _, c := range ref {
		if c < 'A' || c > 'Z' {
			break
		}
		n = n*26 + int(c-'A') + 1
	}
	if n == 0 {
		return fallback
	}
	return n - 1
}

func money(t string) float64 {
	t = strings.NewReplacer("R$", "", ".", "", ",", ".", " ", "").Replace(t)
	v, _ := strconv.ParseFloat(t, 64)
	return v
}

// ParseXLSX lê a planilha de resultados no formato baixado do site da Caixa.
func ParseXLSX(data []byte) ([]loto.Draw, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("arquivo .xlsx inválido")
	}
	var ss shared
	_ = readXML(z, "xl/sharedStrings.xml", &ss) // opcional
	var sh sheet
	if err := readXML(z, "xl/worksheets/sheet1.xml", &sh); err != nil {
		return nil, errors.New("não encontrei a primeira aba da planilha")
	}
	out := []loto.Draw{}
	for _, row := range sh.Rows {
		cells := map[int]string{}
		for i, c := range row.Cells {
			v := c.Value
			switch c.Type {
			case "inlineStr":
				v = c.Inline
			case "s":
				if k, err := strconv.Atoi(v); err == nil && k >= 0 && k < len(ss.Items) {
					v = ss.Items[k].Text + strings.Join(ss.Items[k].Runs, "")
				}
			}
			cells[column(c.Ref, i)] = v
		}
		number, err := strconv.Atoi(cells[0])
		if err != nil {
			continue // cabeçalho
		}
		nums := []int{}
		for i := 2; i <= 16; i++ {
			n, _ := strconv.Atoi(cells[i])
			nums = append(nums, n)
		}
		out = append(out, loto.Draw{Number: number, Date: cells[1], Mask: loto.NewMask(nums),
			Prize15: money(cells[19]), Prize14: money(cells[21])})
	}
	if len(out) == 0 {
		return nil, errors.New("nenhum concurso encontrado na planilha")
	}
	return out, nil
}
