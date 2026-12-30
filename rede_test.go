package main

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func rede(ip string) net.Addr { return &net.IPNet{IP: net.ParseIP(ip), Mask: net.CIDRMask(24, 32)} }

func TestClassificar(t *testing.T) {
	ts, lan := classificar([]net.Addr{
		rede("100.101.102.103"), rede("192.168.0.5"), rede("10.0.0.2"),
		rede("8.8.8.8"), rede("127.0.0.1"), rede("169.254.1.1"),
	})
	if !reflect.DeepEqual(ts, []string{"100.101.102.103"}) {
		t.Fatal("tailscale:", ts)
	}
	if !reflect.DeepEqual(lan, []string{"192.168.0.5", "10.0.0.2"}) {
		t.Fatal("lan:", lan)
	}
}

func TestMontar(t *testing.T) {
	l := montar([]string{"100.1.1.1"}, []string{"192.168.0.5", "192.168.0.5"}, "pc", []string{"meu.exemplo:9000"})
	quer := []string{"100.1.1.1:47800", "meu.exemplo:9000", "192.168.0.5:47800", "pc:47800"}
	if !reflect.DeepEqual(l, quer) {
		t.Fatal(l)
	}
}

func TestExtras(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "enderecos-extras.txt"), []byte("# nota\n100.5.5.5\n\ncasa.ts.net:47800\r\n"), 0o600)
	if l := lerExtras(d); !reflect.DeepEqual(l, []string{"100.5.5.5:47800", "casa.ts.net:47800"}) {
		t.Fatal(l)
	}
}
