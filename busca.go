package main

import (
	"bytes"
	"encoding/binary"
	"net"
	"strconv"
	"time"
)

// Busca na rede: o notebook pergunta pela digital do servidor e o PC responde.
// Serve só para achar o endereço; a conexão ainda confere certificado e chave.
const pergunta = "MEUDESK2?"

func responderBusca(digital string) {
	c, err := net.ListenPacket("udp4", ":"+portaNotebook)
	if err != nil {
		anotar("Busca automática indisponível: %v", err)
		return
	}
	b := make([]byte, 256)
	for {
		n, de, err := c.ReadFrom(b)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if bytes.Equal(b[:n], []byte(pergunta+digital)) {
			c.WriteTo([]byte("MEUDESK2!"+digital), de)
		}
	}
}

func difusao(n *net.IPNet) net.IP {
	ip := n.IP.To4()
	if ip == nil || len(n.Mask) != 4 {
		return nil
	}
	r := make(net.IP, 4)
	binary.BigEndian.PutUint32(r, binary.BigEndian.Uint32(ip)|^binary.BigEndian.Uint32(n.Mask))
	return r
}

func buscarServidor(digital string) []string {
	c, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil
	}
	defer c.Close()
	porta, _ := strconv.Atoi(portaNotebook)
	msg := []byte(pergunta + digital)
	c.WriteTo(msg, &net.UDPAddr{IP: net.IPv4bcast, Port: porta})
	as, _ := net.InterfaceAddrs()
	for _, a := range as {
		if n, ok := a.(*net.IPNet); ok {
			if d := difusao(n); d != nil {
				c.WriteTo(msg, &net.UDPAddr{IP: d, Port: porta})
			}
		}
	}
	c.SetReadDeadline(time.Now().Add(1200 * time.Millisecond))
	b := make([]byte, 256)
	for {
		n, de, err := c.ReadFrom(b)
		if err != nil {
			return nil
		}
		if bytes.Equal(b[:n], []byte("MEUDESK2!"+digital)) {
			ip, _, _ := net.SplitHostPort(de.String())
			return []string{net.JoinHostPort(ip, portaNotebook)}
		}
	}
}
