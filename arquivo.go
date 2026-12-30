package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// recebendo é um arquivo chegando no notebook. Só é salvo; nunca é aberto nem executado.
type recebendo struct {
	f     *os.File
	parte string
	nome  string
	pasta string
	falta int64
}

// nomeSeguro tira caminhos e tudo o que o Windows não aceita em nomes.
func nomeSeguro(n string) string {
	n = n[strings.LastIndexAny(n, `/\`)+1:]
	n = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, n)
	if r := []rune(n); len(r) > 150 {
		ext := []rune(filepath.Ext(n))
		if len(ext) > 20 {
			ext = nil
		}
		n = string(r[:150-len(ext)]) + string(ext)
	}
	n = strings.TrimRight(n, ". ")
	base := strings.ToUpper(strings.TrimSpace(strings.SplitN(n, ".", 2)[0]))
	switch base {
	case "", "CON", "PRN", "AUX", "NUL":
		return "arquivo_" + n
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		return "arquivo_" + n
	}
	return n
}

func abrirRecebimento(pasta string, i infoArquivo) (*recebendo, error) {
	if i.Tam < 0 {
		return nil, errors.New("tamanho inválido")
	}
	if err := os.MkdirAll(pasta, 0o755); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(pasta, "recebendo-*.parte")
	if err != nil {
		return nil, err
	}
	return &recebendo{f: f, parte: f.Name(), nome: nomeSeguro(i.Nome), pasta: pasta, falta: i.Tam}, nil
}

func (r *recebendo) escrever(b []byte) error {
	r.falta -= int64(len(b))
	if r.falta < 0 {
		return errors.New("o arquivo veio maior que o anunciado")
	}
	_, err := r.f.Write(b)
	return err
}

func (r *recebendo) cancelar() {
	r.f.Close()
	os.Remove(r.parte)
}

func (r *recebendo) concluir() (string, error) {
	if r.falta != 0 {
		r.cancelar()
		return "", errors.New("o arquivo chegou incompleto")
	}
	if err := r.f.Close(); err != nil {
		os.Remove(r.parte)
		return "", err
	}
	ext := filepath.Ext(r.nome)
	base := strings.TrimSuffix(r.nome, ext)
	for i := 1; i < 1000; i++ {
		n := r.nome
		if i > 1 {
			n = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		dest := filepath.Join(r.pasta, n)
		if _, err := os.Lstat(dest); os.IsNotExist(err) {
			if err := os.Rename(r.parte, dest); err != nil {
				os.Remove(r.parte)
				return "", err
			}
			return dest, nil
		}
	}
	os.Remove(r.parte)
	return "", errors.New("já existem muitos arquivos com esse nome")
}
