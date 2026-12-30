package main

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// O registro guarda conexões e erros. Nunca guarda o que foi digitado.
var registro struct {
	mu sync.Mutex
	f  *os.File
}

func abrirRegistro(caminho string) {
	modo := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if i, err := os.Stat(caminho); err == nil && i.Size() > 1<<20 {
		modo = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	registro.f, _ = os.OpenFile(caminho, modo, 0o600)
}

func anotar(formato string, a ...any) {
	registro.mu.Lock()
	defer registro.mu.Unlock()
	if registro.f != nil {
		fmt.Fprintf(registro.f, time.Now().Format("02/01/2006 15:04:05 ")+formato+"\r\n", a...)
	}
}
