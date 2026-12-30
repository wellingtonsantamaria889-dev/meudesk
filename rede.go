package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
)

// Faixa 100.64.0.0/10 (CGNAT) — é onde ficam os IPs do Tailscale.
var faixaTailscale = net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

func ehTailscale(ip net.IP) bool { return faixaTailscale.Contains(ip) }

// classificar separa os IPv4 em Tailscale (internet) e rede local.
func classificar(as []net.Addr) (ts, lan []string) {
	for _, a := range as {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := n.IP.To4()
		if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			continue
		}
		switch {
		case ehTailscale(ip):
			ts = append(ts, ip.String())
		case ip.IsPrivate():
			lan = append(lan, ip.String())
		}
	}
	return
}

// comPorta acrescenta a porta do MeuDesk a quem não tiver uma.
func comPorta(host string) string {
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	return net.JoinHostPort(host, portaNotebook)
}

// lerExtras lê endereços escritos à mão em enderecos-extras.txt (um por linha).
func lerExtras(base string) []string {
	b, err := os.ReadFile(filepath.Join(base, "enderecos-extras.txt"))
	if err != nil {
		return nil
	}
	var s []string
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(strings.TrimSuffix(l, "\r"))
		if l != "" && !strings.HasPrefix(l, "#") {
			s = append(s, comPorta(l))
		}
	}
	return s
}

// montar junta os endereços na ordem de tentativa, sem repetir. Tailscale primeiro.
func montar(ts, lan []string, host string, extras []string) []string {
	var l []string
	visto := map[string]bool{}
	add := func(e string) {
		if e != "" && !visto[e] {
			visto[e] = true
			l = append(l, e)
		}
	}
	for _, x := range ts {
		add(comPorta(x))
	}
	for _, x := range extras {
		add(x)
	}
	for _, x := range lan {
		add(comPorta(x))
	}
	if host != "" {
		add(comPorta(host))
	}
	return l
}

// enderecos devolve a lista que vai no conexao.json e se há Tailscale ativo.
func enderecos(base string) (lista []string, temTailscale bool) {
	as, _ := net.InterfaceAddrs()
	ts, lan := classificar(as)
	host, _ := os.Hostname()
	return montar(ts, lan, host, lerExtras(base)), len(ts) > 0
}
