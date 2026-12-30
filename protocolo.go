package main

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// Cada mensagem entre servidor e notebook: 1 byte de tipo, 4 de tamanho, conteúdo.
const (
	msgOla     = 'H' // notebook -> servidor: JSON com chave e nome
	msgQuadro  = 'F' // notebook -> servidor: pedaços da tela que mudaram
	msgAviso   = 'M' // notebook -> servidor: texto para mostrar no visualizador
	msgPing    = 'P'
	msgIniciar = 'S' // servidor -> notebook: começar a enviar a tela
	msgParar   = 'X'
	msgEntrada = 'I' // servidor -> notebook: JSON com mouse e teclado
	msgErro    = 'E'
	msgTelas   = 'T' // notebook -> servidor: JSON com os monitores
	msgArqAbre = 'A' // servidor -> notebook: JSON com nome e tamanho
	msgArqByte = 'B'
	msgArqFim  = 'C'
	msgArqNao  = 'Z' // envio cancelado
	msgArqRes  = 'R' // notebook -> servidor: JSON com o resultado
	msgTomado  = 'X' // servidor -> página: o controle foi aberto em outra aba

	versaoApp   = "2.1.0"
	versaoProto = 2
	pedacoArq   = 64 << 10

	limiteOla     = 4 << 10
	limiteEntrada = 1 << 20
	limiteQuadro  = 64 << 20

	intervaloPing = 4 * time.Second
	semResposta   = 35 * time.Second
)

type canal struct {
	c  net.Conn
	mu sync.Mutex
}

func (k *canal) enviar(tipo byte, dados []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.c.SetWriteDeadline(time.Now().Add(20 * time.Second))
	b := make([]byte, 5+len(dados))
	b[0] = tipo
	binary.BigEndian.PutUint32(b[1:], uint32(len(dados)))
	copy(b[5:], dados)
	_, err := k.c.Write(b)
	return err
}

func (k *canal) receber(limite uint32, prazo time.Duration) (byte, []byte, error) {
	k.c.SetReadDeadline(time.Now().Add(prazo))
	var cab [5]byte
	if _, err := io.ReadFull(k.c, cab[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(cab[1:])
	if n > limite {
		return 0, nil, errors.New("mensagem grande demais")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(k.c, b)
	return cab[0], b, err
}

type ola struct {
	Chave  string `json:"chave"`
	Nome   string `json:"nome"`
	SO     string `json:"so"`
	Versao int    `json:"versao"`
}

type monitor struct {
	X         int  `json:"-"`
	Y         int  `json:"-"`
	W         int  `json:"w"`
	H         int  `json:"h"`
	Principal bool `json:"principal"`
}

type infoArquivo struct {
	Nome string `json:"nome"`
	Tam  int64  `json:"tam"`
}

type resArquivo struct {
	Erro  string `json:"erro"`
	Salvo string `json:"salvo"`
}

// conexao.json: vai junto com o programa para o notebook.
type conexao struct {
	Enderecos []string `json:"enderecos"`
	Digital   string   `json:"digital"` // SHA-256 do certificado do servidor
	Chave     string   `json:"chave"`
}

type evento struct {
	T    string  `json:"t"` // mover, baixar, soltar, roda, tecla, texto, ok, config
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	B    int     `json:"b"`
	D    int     `json:"d"`
	H    bool    `json:"h"`
	VK   int     `json:"vk"`
	Mods []int   `json:"mods"`
	S    string  `json:"s"`
	Q    int     `json:"q"`    // config: qualidade do JPEG
	Tela int     `json:"tela"` // config: número do monitor
}
