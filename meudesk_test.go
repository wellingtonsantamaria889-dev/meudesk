package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestMudancas(t *testing.T) {
	a := &tela{w: 300, h: 200, pix: make([]byte, 300*200*4)}
	b := &tela{w: 300, h: 200, pix: make([]byte, 300*200*4)}
	if n := len(mudancas(a, b)); n != 0 {
		t.Fatal("telas iguais geraram mudança", n)
	}
	b.pix[(199*300+299)*4] = 9
	r := mudancas(a, b)
	if len(r) != 1 || r[0].Min.X != 256 || r[0].Max.X != 300 || r[0].Max.Y != 200 {
		t.Fatal(r)
	}
	if len(mudancas(nil, b)) != 2 {
		t.Fatal("a primeira tela deve ir inteira")
	}
}

func TestProtecaoDaPagina(t *testing.T) {
	h := (&servidor{maquinas: map[int]*maquina{}}).rotas()
	casos := []struct {
		host, origem, cab string
		quer              int
	}{
		{"127.0.0.1:47801", "", "1", 200},
		{"127.0.0.1:47801", "", "", 403},
		{"127.0.0.1:47801", "https://mal.example", "1", 403},
		{"mal.example:47801", "", "1", 403},
	}
	for _, c := range casos {
		r := httptest.NewRequest(http.MethodGet, "/api/lista", nil)
		r.Host = c.host
		if c.origem != "" {
			r.Header.Set("Origin", c.origem)
		}
		r.Header.Set("X-MeuDesk", c.cab)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.quer {
			t.Errorf("%+v: %d", c, w.Code)
		}
	}
}

func TestNomeSeguro(t *testing.T) {
	for de, quer := range map[string]string{
		`..\..\Windows\a.exe`: "a.exe", "../x/y.txt": "y.txt", "a:b.txt": "a_b.txt",
		"CON.txt": "arquivo_CON.txt", "..": "arquivo_", "nota. ": "nota", "ração.pdf": "ração.pdf",
	} {
		if v := nomeSeguro(de); v != quer {
			t.Errorf("%q: %q, queria %q", de, v, quer)
		}
	}
}

func TestReceberArquivo(t *testing.T) {
	p := t.TempDir()
	for i, quer := range []string{"a.txt", "a (2).txt"} {
		r, err := abrirRecebimento(p, infoArquivo{"a.txt", 3})
		if err != nil {
			t.Fatal(err)
		}
		r.escrever([]byte("oi!"))
		d, err := r.concluir()
		if err != nil || filepath.Base(d) != quer {
			t.Fatal(i, d, err)
		}
	}
	r, _ := abrirRecebimento(p, infoArquivo{"b.txt", 9})
	r.escrever([]byte("curto"))
	if _, err := r.concluir(); err == nil {
		t.Fatal("aceitou arquivo incompleto")
	}
	if l, _ := os.ReadDir(p); len(l) != 2 {
		t.Fatal("sobrou arquivo parcial")
	}
}
