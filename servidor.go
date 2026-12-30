package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	portaNotebook = "47800"
	portaPagina   = "47801"
	pastaNotebook = "levar-para-o-notebook"
)

//go:embed pagina.html
var pagina []byte

//go:embed recursos/icone.ico
var icone []byte

type maquina struct {
	*canal
	id    int
	nome  string
	ip    string
	mu    sync.Mutex
	visor *visor
	so    string
	lat   atomic.Int64 // ida e volta em ms; -1 enquanto não mede
	ping  atomic.Int64
	envio sync.Mutex // um arquivo por vez
	res   chan resArquivo
	fim   chan struct{}
}

type visor struct {
	fila chan []byte
	fim  chan struct{}
	uma  sync.Once
}

func (v *visor) fechar() { v.uma.Do(func() { close(v.fim) }) }

type servidor struct {
	chave    string
	mu       sync.Mutex
	maquinas map[int]*maquina
	proximo  int
	mudou    func()
	pagina   net.Listener
	rede     net.Listener
	digital  string
	base     string
}

var errJaAberto = errors.New("o MeuDesk já está aberto neste PC")

func (s *servidor) nomes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := []string{}
	for _, m := range s.maquinas {
		l = append(l, m.nome)
	}
	sort.Strings(l)
	return l
}

// identidade cria (só na primeira vez) o certificado e a chave de acesso.
func identidade(pasta string) (tls.Certificate, string, string, error) {
	var nada tls.Certificate
	if err := os.MkdirAll(pasta, 0o700); err != nil {
		return nada, "", "", err
	}
	cp, kp, tp := filepath.Join(pasta, "certificado.pem"), filepath.Join(pasta, "privada.pem"), filepath.Join(pasta, "chave.txt")
	cert, err := tls.LoadX509KeyPair(cp, kp)
	if os.IsNotExist(err) {
		priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nada, "", "", err
		}
		serie, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
		m := &x509.Certificate{SerialNumber: serie, Subject: pkix.Name{CommonName: "MeuDesk"},
			NotBefore: time.Now().Add(-48 * time.Hour), NotAfter: time.Now().AddDate(20, 0, 0),
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		der, err := x509.CreateCertificate(rand.Reader, m, m, &priv.PublicKey, priv)
		if err != nil {
			return nada, "", "", err
		}
		kd, _ := x509.MarshalECPrivateKey(priv)
		if err := os.WriteFile(kp, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd}), 0o600); err != nil {
			return nada, "", "", err
		}
		if err := os.WriteFile(cp, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
			return nada, "", "", err
		}
		cert, err = tls.LoadX509KeyPair(cp, kp)
		if err != nil {
			return nada, "", "", err
		}
	} else if err != nil {
		return nada, "", "", err
	}
	tb, err := os.ReadFile(tp)
	if os.IsNotExist(err) {
		var r [32]byte
		rand.Read(r[:])
		tb = []byte(hex.EncodeToString(r[:]))
		err = os.WriteFile(tp, tb, 0o600)
	}
	if err != nil {
		return nada, "", "", err
	}
	chave := strings.TrimSpace(string(tb))
	if len(chave) < 32 {
		return nada, "", "", fmt.Errorf("%s está inválido; apague a pasta dados para gerar outra chave", tp)
	}
	d := sha256.Sum256(cert.Certificate[0])
	return cert, hex.EncodeToString(d[:]), chave, nil
}

func prepararPasta(base, digital, chave string) error {
	dest := filepath.Join(base, pastaNotebook)
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	lista, _ := enderecos(base)
	b, _ := json.MarshalIndent(conexao{lista, digital, chave}, "", "  ")
	if err := os.WriteFile(filepath.Join(dest, "conexao.json"), b, 0o600); err != nil {
		return err
	}
	eu, err := os.Executable()
	if err != nil {
		return err
	}
	o, err := os.ReadFile(eu)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, "MeuDesk.exe"), o, 0o755)
}

func (s *servidor) receberNotebook(c net.Conn) {
	defer c.Close()
	k := &canal{c: c}
	t, b, err := k.receber(limiteOla, 10*time.Second)
	if err != nil || t != msgOla {
		return
	}
	var o ola
	if json.Unmarshal(b, &o) != nil || subtle.ConstantTimeCompare([]byte(o.Chave), []byte(s.chave)) != 1 {
		k.enviar(msgErro, []byte("chave recusada; copie a pasta "+pastaNotebook+" de novo"))
		anotar("Conexão recusada (chave errada) de %v", c.RemoteAddr())
		return
	}
	if o.Versao != versaoProto {
		k.enviar(msgErro, []byte("as versões são diferentes; copie a pasta "+pastaNotebook+" de novo"))
		anotar("Conexão recusada (versão diferente) de %v", c.RemoteAddr())
		return
	}
	if n := []rune(o.Nome); len(n) > 60 {
		o.Nome = string(n[:60])
	}
	ip, _, _ := net.SplitHostPort(c.RemoteAddr().String())
	s.mu.Lock()
	s.proximo++
	m := &maquina{canal: k, id: s.proximo, nome: o.Nome, ip: ip, so: o.SO, res: make(chan resArquivo, 1), fim: make(chan struct{})}
	m.lat.Store(-1)
	s.maquinas[m.id] = m
	s.mu.Unlock()
	anotar("Conectado: %q (%s)", m.nome, m.ip)
	s.mudou()
	defer func() {
		close(m.fim)
		s.mu.Lock()
		delete(s.maquinas, m.id)
		s.mu.Unlock()
		m.mu.Lock()
		if m.visor != nil {
			m.visor.fechar()
		}
		m.mu.Unlock()
		anotar("Desconectado: %q", m.nome)
		s.mudou()
	}()
	go func() {
		for {
			m.ping.Store(time.Now().UnixMicro())
			if m.enviar(msgPing, nil) != nil {
				c.Close()
				return
			}
			select {
			case <-m.fim:
				return
			case <-time.After(intervaloPing):
			}
		}
	}()
	for {
		t, b, err := m.receber(limiteQuadro, semResposta)
		if err != nil {
			return
		}
		switch t {
		case msgPing:
			m.lat.Store((time.Now().UnixMicro() - m.ping.Load()) / 1000)
			continue
		case msgArqRes:
			var r resArquivo
			if json.Unmarshal(b, &r) != nil {
				r.Erro = "resposta inválida"
			}
			select {
			case m.res <- r:
			default:
			}
			continue
		case msgQuadro, msgAviso, msgTelas:
		default:
			continue
		}
		m.mu.Lock()
		v := m.visor
		m.mu.Unlock()
		if v == nil {
			continue
		}
		select {
		case v.fila <- embrulhar(t, b):
		case <-v.fim:
		}
	}
}

func embrulhar(t byte, b []byte) []byte {
	p := make([]byte, 5+len(b))
	binary.BigEndian.PutUint32(p, uint32(len(b)+1))
	p[4] = t
	copy(p[5:], b)
	return p
}

func (s *servidor) achar(r *http.Request) *maquina {
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.maquinas[id]
}

func (s *servidor) lista(w http.ResponseWriter, r *http.Request) {
	type item struct {
		ID   int    `json:"id"`
		Nome string `json:"nome"`
		IP   string `json:"ip"`
		SO   string `json:"so"`
		Lat  int64  `json:"lat"`
	}
	l := []item{}
	s.mu.Lock()
	for _, m := range s.maquinas {
		l = append(l, item{m.id, m.nome, m.ip, m.so, m.lat.Load()})
	}
	s.mu.Unlock()
	sort.Slice(l, func(i, j int) bool { return l[i].ID < l[j].ID })
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(l)
}

func (s *servidor) ver(w http.ResponseWriter, r *http.Request) {
	m := s.achar(r)
	f, ok := w.(http.Flusher)
	if m == nil || !ok {
		http.Error(w, "computador desconectado", 404)
		return
	}
	v := &visor{fila: make(chan []byte, 4), fim: make(chan struct{})}
	m.mu.Lock()
	if m.visor != nil {
		m.visor.fechar() // abrir em outra aba assume o controle
	}
	m.visor = v
	m.enviar(msgIniciar, nil)
	m.mu.Unlock()
	defer func() {
		v.fechar()
		m.mu.Lock()
		if m.visor == v {
			m.visor = nil
			m.enviar(msgParar, nil)
		}
		m.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.WriteHeader(200)
	f.Flush()
	for {
		select {
		case p := <-v.fila:
			if _, err := w.Write(p); err != nil {
				return
			}
			f.Flush()
		case <-v.fim:
			m.mu.Lock()
			outro := m.visor != v
			m.mu.Unlock()
			if outro {
				w.Write(embrulhar(msgTomado, nil))
				f.Flush()
			}
			return
		case <-r.Context().Done():
			return
		}
	}
}

func (s *servidor) entrada(w http.ResponseWriter, r *http.Request) {
	m := s.achar(r)
	if m == nil {
		http.Error(w, "computador desconectado", 404)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limiteEntrada))
	if err != nil {
		http.Error(w, "grande demais", 413)
		return
	}
	if m.enviar(msgEntrada, b) != nil {
		http.Error(w, "computador desconectado", 404)
		return
	}
	w.WriteHeader(204)
}

// arquivo repassa um arquivo da página para o notebook, em pedaços.
func (s *servidor) arquivo(w http.ResponseWriter, r *http.Request) {
	m := s.achar(r)
	if m == nil {
		http.Error(w, "computador desconectado", 404)
		return
	}
	if r.ContentLength < 0 {
		http.Error(w, "tamanho desconhecido", 411)
		return
	}
	if !m.envio.TryLock() {
		http.Error(w, "já há um envio em andamento", 409)
		return
	}
	defer m.envio.Unlock()
	select {
	case <-m.res:
	default:
	}
	nome := r.URL.Query().Get("nome")
	b, _ := json.Marshal(infoArquivo{nome, r.ContentLength})
	if m.enviar(msgArqAbre, b) != nil {
		http.Error(w, "computador desconectado", 404)
		return
	}
	responder := func(x resArquivo) {
		if x.Erro != "" {
			anotar("Envio para %q falhou: %s", m.nome, x.Erro)
			http.Error(w, x.Erro, 422)
			return
		}
		anotar("Arquivo de %d bytes enviado para %q", r.ContentLength, m.nome)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(x)
	}
	buf := make([]byte, pedacoArq)
	for {
		select {
		case x := <-m.res: // o notebook desistiu no meio (disco cheio, por exemplo)
			responder(x)
			return
		default:
		}
		n, err := io.ReadFull(r.Body, buf)
		if n > 0 && m.enviar(msgArqByte, buf[:n]) != nil {
			http.Error(w, "computador desconectado", 404)
			return
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			m.enviar(msgArqNao, nil)
			return
		}
	}
	if r.Context().Err() != nil {
		m.enviar(msgArqNao, nil)
		return
	}
	m.enviar(msgArqFim, nil)
	select {
	case x := <-m.res:
		responder(x)
	case <-m.fim:
		http.Error(w, "computador desconectado", 404)
	case <-time.After(60 * time.Second):
		http.Error(w, "o computador não confirmou o arquivo", 504)
	}
}

// protegido impede que outros sites abertos no navegador usem a página de controle.
func protegido(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		okHost := r.Host == "127.0.0.1:"+portaPagina || r.Host == "localhost:"+portaPagina
		o := r.Header.Get("Origin")
		okOrigem := o == "" || o == "http://"+r.Host
		sf := r.Header.Get("Sec-Fetch-Site")
		api := strings.HasPrefix(r.URL.Path, "/api/")
		okSite := !api || ((sf == "" || sf == "same-origin") && r.Header.Get("X-MeuDesk") == "1")
		if !okHost || !okOrigem || !okSite {
			http.Error(w, "recusado", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'")
		h.ServeHTTP(w, r)
	})
}

func (s *servidor) rotas() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(pagina)
	})
	mux.HandleFunc("GET /icone.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Write(icone)
	})
	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, r *http.Request) {
		l, ts := enderecos(s.base)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"enderecos": l, "tailscale": ts, "versao": versaoApp})
	})
	mux.HandleFunc("GET /api/lista", s.lista)
	mux.HandleFunc("GET /api/ver", s.ver)
	mux.HandleFunc("POST /api/entrada", s.entrada)
	mux.HandleFunc("POST /api/arquivo", s.arquivo)
	return protegido(mux)
}

// prepararServidor cria chaves e pasta e reserva as portas.
func prepararServidor(base string) (*servidor, error) {
	// A página de controle só existe dentro deste PC (127.0.0.1).
	lp, err := net.Listen("tcp", "127.0.0.1:"+portaPagina)
	if err != nil {
		if c, e := net.DialTimeout("tcp", "127.0.0.1:"+portaPagina, time.Second); e == nil {
			c.Close()
			return nil, errJaAberto
		}
		return nil, err
	}
	dados := filepath.Join(base, "dados")
	cert, digital, chave, err := identidade(dados)
	if err != nil {
		return nil, fmt.Errorf("não consegui preparar a pasta de dados: %w", err)
	}
	abrirRegistro(filepath.Join(dados, "registro.txt"))
	ln, err := tls.Listen("tcp", ":"+portaNotebook, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	if err != nil {
		return nil, err
	}
	if err := prepararPasta(base, digital, chave); err != nil {
		return nil, fmt.Errorf("não consegui criar a pasta %s: %w", pastaNotebook, err)
	}
	return &servidor{chave: chave, digital: digital, maquinas: map[int]*maquina{}, mudou: func() {}, pagina: lp, rede: ln, base: base}, nil
}

func (s *servidor) servir() {
	anotar("MeuDesk %s aberto", versaoApp)
	go responderBusca(s.digital)
	go func() {
		for {
			c, err := s.rede.Accept()
			if err != nil {
				time.Sleep(200 * time.Millisecond)
				continue
			}
			go s.receberNotebook(c)
		}
	}()
	hs := &http.Server{Handler: s.rotas(), ReadHeaderTimeout: 10 * time.Second}
	go func() { anotar("Painel encerrado: %v", hs.Serve(s.pagina)) }()
}
