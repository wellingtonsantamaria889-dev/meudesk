package main

import "testing"

func TestBuscaNaRede(t *testing.T) {
	go responderBusca("abc")
	var l []string
	for i := 0; i < 3 && len(l) == 0; i++ {
		l = buscarServidor("abc")
	}
	if len(l) != 1 {
		t.Skip("rede sem difusão neste ambiente")
	}
	if x := buscarServidor("outro"); len(x) != 0 {
		t.Fatal("respondeu a uma digital diferente", x)
	}
}
