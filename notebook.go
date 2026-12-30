//go:build windows

package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"
)

func rodarNotebook(arq []byte) error {
	var cx conexao
	if err := json.Unmarshal(arq, &cx); err != nil || len(cx.Enderecos) == 0 || cx.Chave == "" {
		return errors.New("o arquivo conexao.json está incompleto; copie a pasta de novo do PC")
	}
	digital, err := hex.DecodeString(cx.Digital)
	if err != nil || len(digital) != sha256.Size {
		return errors.New("a identificação do servidor em conexao.json é inválida")
	}
	if !primeiraVez("MeuDeskControlado") {
		focarExistente()
		return nil
	}
	j := &janela{papel: "Este computador pode ser controlado  ·  versão " + versaoApp}
	j.botoes = []botaoJan{
		{"Encerrar acesso", func() { pPostMsg.Call(j.h, 0x10, 0, 0) }},
		{"Arquivos recebidos", func() {
			os.MkdirAll(pastaRecebidos(), 0o755)
			exec.Command("explorer", pastaRecebidos()).Start()
		}},
	}
	procurando := func() {
		j.definir(corCinza, "Procurando o seu PC", "Deixe o MeuDesk aberto no PC que controla, com os dois na mesma rede. A conexão acontece sozinha.")
	}
	procurando()
	j.rodar(func() {
		go func() {
			runtime.LockOSThread()
			manterAcordado(true)
			select {}
		}()
		for {
			k, onde := conectar(cx.Enderecos, digital)
			if k == nil {
				k, onde = conectar(buscarServidor(cx.Digital), digital)
			}
			if k == nil {
				time.Sleep(2 * time.Second)
				continue
			}
			anotar("Conectado ao PC em %s", onde)
			err := (&sessao{canal: k, j: j}).atender(cx.Chave)
			k.c.Close()
			anotar("Conexão encerrada: %v", err)
			var r errRecusado
			if errors.As(err, &r) {
				j.definir(corAmbar, "Conexão recusada", "O PC respondeu: "+string(r)+".")
				time.Sleep(12 * time.Second)
			} else {
				procurando()
				time.Sleep(2 * time.Second)
			}
		}
	})
	return nil
}

type errRecusado string

func (e errRecusado) Error() string { return string(e) }

func pastaRecebidos() string {
	h, err := os.UserHomeDir()
	if err != nil {
		h = os.TempDir()
	}
	return filepath.Join(h, "Downloads", "MeuDesk")
}

func conectar(enderecos []string, digital []byte) (*canal, string) {
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS13,
		// O certificado é próprio: em vez de uma autoridade, conferimos a digital exata.
		InsecureSkipVerify: true,
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) == 0 {
				return errors.New("sem certificado")
			}
			d := sha256.Sum256(s.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(d[:], digital) != 1 {
				return errors.New("este não é o seu servidor")
			}
			return nil
		},
	}
	type res struct {
		k *canal
		e string
	}
	ch := make(chan res, len(enderecos))
	for _, e := range enderecos {
		go func(e string) {
			c, err := tls.DialWithDialer(&net.Dialer{Timeout: 4 * time.Second}, "tcp", e, cfg)
			if err != nil {
				ch <- res{}
				return
			}
			ch <- res{&canal{c: c}, e}
		}(e)
	}
	var ganhou *canal
	onde := ""
	for range enderecos {
		r := <-ch
		if r.k == nil {
			continue
		}
		if ganhou == nil {
			ganhou, onde = r.k, r.e
		} else {
			r.k.c.Close()
		}
	}
	return ganhou, onde
}

// sessao é uma conexão com o PC, do ponto de vista do computador controlado.
type sessao struct {
	*canal
	j         *janela
	parar     chan struct{}
	oks       chan struct{}
	apertados map[int]bool
	mods      map[int]bool
	numTela   atomic.Int32
	qualidade atomic.Int32
	atual     atomic.Pointer[monitor]
	recebe    *recebendo
}

func (s *sessao) livre() {
	s.j.definir(corVerde, "Conectado ao seu PC", "O PC pode abrir esta tela quando quiser. Para impedir, encerre o acesso.")
}

func (s *sessao) encerrar() {
	if s.parar != nil {
		close(s.parar)
		s.parar = nil
		anotar("O PC parou de ver a tela")
		s.livre()
	}
	for b := range s.apertados {
		botao(b, false)
	}
	for m := range s.mods {
		tecla(m, false)
	}
	clear(s.apertados)
	clear(s.mods)
	if s.recebe != nil {
		s.recebe.cancelar()
		s.recebe = nil
	}
}

func (s *sessao) resultado(salvo string, err error) {
	r := resArquivo{Salvo: salvo}
	if err != nil {
		r.Erro = "não foi possível salvar o arquivo: " + err.Error()
	}
	b, _ := json.Marshal(r)
	s.enviar(msgArqRes, b)
}

func (s *sessao) atender(chave string) error {
	s.oks = make(chan struct{}, 1)
	s.apertados, s.mods = map[int]bool{}, map[int]bool{}
	s.qualidade.Store(75)
	nome, _ := os.Hostname()
	b, _ := json.Marshal(ola{Chave: chave, Nome: nome, SO: nomeWindows(), Versao: versaoProto})
	if err := s.enviar(msgOla, b); err != nil {
		return err
	}
	defer s.encerrar()
	aceito := false
	bloqueio := time.Time{}
	for {
		t, dados, err := s.receber(limiteEntrada, semResposta)
		if err != nil {
			return err
		}
		if t == msgErro {
			return errRecusado(dados)
		}
		if !aceito {
			aceito = true
			s.livre()
		}
		switch t {
		case msgPing:
			if err := s.enviar(msgPing, nil); err != nil {
				return err
			}
		case msgIniciar:
			s.encerrar()
			s.parar = make(chan struct{})
			s.numTela.Store(0)
			s.atual.Store(nil)
			select {
			case <-s.oks:
			default:
			}
			anotar("O PC está vendo e controlando a tela")
			s.j.definir(corAmbar, "Sendo controlado agora", "O seu PC está vendo esta tela e pode usar o mouse e o teclado.")
			go s.transmitir(s.parar)
		case msgParar:
			s.encerrar()
		case msgArqAbre:
			var i infoArquivo
			if s.recebe != nil {
				s.recebe.cancelar()
				s.recebe = nil
			}
			err := errors.New("a tela não está aberta no PC")
			if s.parar != nil {
				if err = json.Unmarshal(dados, &i); err == nil {
					s.recebe, err = abrirRecebimento(pastaRecebidos(), i)
				}
			}
			if err != nil {
				s.resultado("", err)
			}
		case msgArqByte:
			if s.recebe != nil {
				if err := s.recebe.escrever(dados); err != nil {
					s.recebe.cancelar()
					s.recebe = nil
					s.resultado("", err)
				}
			}
		case msgArqFim:
			if s.recebe != nil {
				dest, err := s.recebe.concluir()
				s.recebe = nil
				if err == nil {
					anotar("Arquivo recebido: %s", dest)
				}
				s.resultado(dest, err)
			}
		case msgArqNao:
			if s.recebe != nil {
				s.recebe.cancelar()
				s.recebe = nil
			}
		case msgEntrada:
			if s.parar == nil {
				continue
			}
			var evs []evento
			if json.Unmarshal(dados, &evs) != nil {
				continue
			}
			ok := true
			for _, e := range evs {
				ok = s.aplicar(e) && ok
			}
			if !ok && time.Since(bloqueio) > 5*time.Second {
				bloqueio = time.Now()
				s.enviar(msgAviso, []byte("O Windows bloqueou este comando. Se houver uma janela de administrador aberta, clique nela pelo próprio computador."))
			}
		}
	}
}

func (s *sessao) mover(e evento) bool {
	m := s.atual.Load()
	return m == nil || mover(*m, e.X, e.Y)
}

func (s *sessao) aplicar(e evento) bool {
	ok := true
	switch e.T {
	case "ok":
		select {
		case s.oks <- struct{}{}:
		default:
		}
	case "config":
		if e.Q > 0 {
			s.qualidade.Store(int32(max(30, min(95, e.Q))))
		}
		s.numTela.Store(int32(max(0, e.Tela)))
	case "mover":
		ok = s.mover(e)
	case "baixar":
		for _, m := range e.Mods {
			s.mods[m] = true
			ok = tecla(m, true) && ok
		}
		ok = s.mover(e) && botao(e.B, true) && ok
		s.apertados[e.B] = true
		time.Sleep(20 * time.Millisecond) // dá tempo de o programa notar o clique antes do arraste
	case "soltar":
		if s.apertados[e.B] {
			ok = s.mover(e)
			time.Sleep(20 * time.Millisecond)
			ok = botao(e.B, false) && ok
			delete(s.apertados, e.B)
		}
		if len(s.apertados) == 0 {
			for m := range s.mods {
				tecla(m, false)
			}
			clear(s.mods)
		}
	case "roda":
		ok = s.mover(e) && roda(e.D, e.H)
	case "tecla":
		for _, m := range e.Mods {
			ok = tecla(m, true) && ok
		}
		ok = tecla(e.VK, true) && ok
		ok = tecla(e.VK, false) && ok
		for i := len(e.Mods) - 1; i >= 0; i-- {
			ok = tecla(e.Mods[i], false) && ok
		}
	case "texto":
		ok = digitar(e.S)
	}
	return ok
}

func (s *sessao) transmitir(parar chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var antes *tela
	var lista []byte
	var qAntes, nAntes int32 = 0, -1
	falhou := false
	for {
		inicio := time.Now()
		select {
		case <-parar:
			return
		default:
		}
		ms := monitores()
		if b, _ := json.Marshal(ms); !bytes.Equal(b, lista) {
			lista = b
			s.enviar(msgTelas, b)
		}
		n, q := s.numTela.Load(), s.qualidade.Load()
		if n != nAntes || q != qAntes {
			antes, nAntes, qAntes = nil, n, q
		}
		var t *tela
		err := errors.New("sem monitor")
		if len(ms) > 0 {
			m := ms[0]
			if int(n) < len(ms) {
				m = ms[n]
			}
			s.atual.Store(&m)
			t, err = capturar(m)
		}
		if err != nil {
			if !falhou {
				s.enviar(msgAviso, []byte("Não consigo ver a tela agora. O computador pode estar bloqueado ou pedindo permissão de administrador: resolva por lá."))
			}
			falhou, antes = true, nil
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if falhou {
			falhou = false
			s.enviar(msgAviso, nil)
		}
		if rs := mudancas(antes, t); len(rs) > 0 {
			if s.enviar(msgQuadro, montarQuadro(t, rs, int(q))) != nil {
				return
			}
			antes = t
			// Só manda o próximo quando o PC desenhar este: a imagem não acumula atraso.
			select {
			case <-s.oks:
			case <-parar:
				return
			case <-time.After(3 * time.Second):
			}
		}
		if d := 40*time.Millisecond - time.Since(inicio); d > 0 {
			time.Sleep(d)
		}
	}
}
