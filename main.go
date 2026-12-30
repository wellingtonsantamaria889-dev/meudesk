//go:build windows

// MeuDesk: acesso remoto próprio, na rede local.
// Com conexao.json ao lado, é o computador controlado; sem ele, é o PC que controla.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func abrirNoWindows(alvo string) {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", alvo).Start()
}

func falha(err error) {
	anotar("ERRO: %v", err)
	caixa(0, "O MeuDesk não conseguiu abrir.\n\n"+err.Error(), 0x10)
	os.Exit(1)
}

func main() {
	eu, err := os.Executable()
	if err != nil {
		falha(err)
	}
	base := filepath.Dir(eu)
	arq, err := os.ReadFile(filepath.Join(base, "conexao.json"))
	if err == nil {
		abrirRegistro(filepath.Join(base, "registro.txt"))
		if err := rodarNotebook(arq); err != nil {
			falha(err)
		}
		return
	}
	if !os.IsNotExist(err) {
		falha(err)
	}
	abrirServidor(base)
}

func abrirServidor(base string) {
	url := "http://127.0.0.1:" + portaPagina
	s, err := prepararServidor(base)
	if errors.Is(err, errJaAberto) {
		focarExistente()
		abrirNoWindows(url)
		return
	}
	if err != nil {
		falha(err)
	}
	j := &janela{papel: "Este PC controla  ·  versão " + versaoApp}
	j.botoes = []botaoJan{
		{"Abrir painel", func() { abrirNoWindows(url) }},
		{"Pasta para o outro computador", func() { exec.Command("explorer", filepath.Join(base, pastaNotebook)).Start() }},
	}
	j.aoFechar = func() bool {
		return len(s.nomes()) == 0 || caixa(j.h, "Há computador conectado. Encerrar o MeuDesk mesmo assim?", 0x24) == 6
	}
	s.mudou = func() {
		n := s.nomes()
		switch len(n) {
		case 0:
			_, ts := enderecos(base)
			via := "Os dois precisam estar na mesma rede."
			if ts {
				via = "Internet pronta (Tailscale ativo): funciona de qualquer lugar."
			}
			j.definir(corCinza, "Aguardando computadores", "Copie a pasta \""+pastaNotebook+"\" para o outro computador e abra o MeuDesk de dentro dela. "+via)
		case 1:
			j.definir(corVerde, n[0]+" conectado", "Abra o painel para ver a tela e controlar.")
		default:
			j.definir(corVerde, fmt.Sprintf("%d computadores conectados", len(n)), strings.Join(n, ", "))
		}
	}
	s.mudou()
	j.rodar(func() { s.servir(); abrirNoWindows(url) })
	anotar("MeuDesk encerrado")
}
