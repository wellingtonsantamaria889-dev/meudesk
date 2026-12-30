//go:build windows

package main

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pGetDC      = user32.NewProc("GetDC")
	pEnumMon    = user32.NewProc("EnumDisplayMonitors")
	pMonInfo    = user32.NewProc("GetMonitorInfoW")
	pRtlVersion = syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion")
	pReleaseDC  = user32.NewProc("ReleaseDC")
	pMetrics    = user32.NewProc("GetSystemMetrics")
	pSendInput  = user32.NewProc("SendInput")
	pMapVK      = user32.NewProc("MapVirtualKeyW")
	pCompatDC   = gdi32.NewProc("CreateCompatibleDC")
	pDIB        = gdi32.NewProc("CreateDIBSection")
	pSelect     = gdi32.NewProc("SelectObject")
	pBitBlt     = gdi32.NewProc("BitBlt")
	pDelObj     = gdi32.NewProc("DeleteObject")
	pDelDC      = gdi32.NewProc("DeleteDC")
	pExecState  = kernel32.NewProc("SetThreadExecutionState")
)

// manterAcordado vale para a thread atual enquanto ela existir.
func manterAcordado(sim bool) {
	f := uintptr(0x80000000)
	if sim {
		f |= 1 | 2
	}
	pExecState.Call(f)
}

type bitmapInfo struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Compression   uint32
	SizeImage     uint32
	XPels, YPels  int32
	Used, Import  uint32
	Cores         uint32
}

type retangulo struct{ E, C, D, B int32 }

type infoMonitor struct {
	tam            uint32
	area, trabalho retangulo
	flags          uint32
}

var (
	muMon   sync.Mutex
	achados []monitor
	cbMon   = syscall.NewCallback(func(h, dc, r, p uintptr) uintptr {
		i := infoMonitor{}
		i.tam = uint32(unsafe.Sizeof(i))
		if ok, _, _ := pMonInfo.Call(h, uintptr(unsafe.Pointer(&i))); ok != 0 {
			achados = append(achados, monitor{int(i.area.E), int(i.area.C), int(i.area.D - i.area.E), int(i.area.B - i.area.C), i.flags&1 != 0})
		}
		return 1
	})
)

// monitores devolve os monitores ligados, com o principal primeiro.
func monitores() []monitor {
	muMon.Lock()
	defer muMon.Unlock()
	achados = nil
	pEnumMon.Call(0, 0, cbMon, 0)
	l := achados
	sort.SliceStable(l, func(i, j int) bool { return l[i].Principal && !l[j].Principal })
	return l
}

func nomeWindows() string {
	var v struct {
		tam, maior, menor, build, plataforma uint32
		sp                                   [128]uint16
	}
	v.tam = uint32(unsafe.Sizeof(v))
	pRtlVersion.Call(uintptr(unsafe.Pointer(&v)))
	n := fmt.Sprintf("Windows %d.%d", v.maior, v.menor)
	if v.maior == 10 {
		n = "Windows 10"
		if v.build >= 22000 {
			n = "Windows 11"
		}
	}
	return fmt.Sprintf("%s (build %d)", n, v.build)
}

func capturar(m monitor) (*tela, error) {
	w, h := m.W, m.H
	if w <= 0 || h <= 0 {
		return nil, errors.New("sem tela")
	}
	dc, _, _ := pGetDC.Call(0)
	if dc == 0 {
		return nil, errors.New("sem acesso à tela")
	}
	defer pReleaseDC.Call(0, dc)
	mem, _, _ := pCompatDC.Call(dc)
	if mem == 0 {
		return nil, errors.New("CreateCompatibleDC falhou")
	}
	defer pDelDC.Call(mem)
	bi := bitmapInfo{Width: int32(w), Height: int32(-h), Planes: 1, Bits: 32}
	bi.Size = 40
	var bits unsafe.Pointer
	bmp, _, _ := pDIB.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil, errors.New("CreateDIBSection falhou")
	}
	defer pDelObj.Call(bmp)
	ant, _, _ := pSelect.Call(mem, bmp)
	defer pSelect.Call(mem, ant)
	if r, _, _ := pBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), dc, uintptr(m.X), uintptr(m.Y), 0x00CC0020|0x40000000); r == 0 {
		return nil, errors.New("tela protegida")
	}
	t := &tela{w: w, h: h, pix: make([]byte, w*h*4)}
	copy(t.pix, unsafe.Slice((*byte)(bits), len(t.pix)))
	return t, nil
}

// INPUT de 64 bits: 40 bytes, com a união começando no byte 8.
type entradaMouse struct {
	tipo, _     uint32
	dx, dy      int32
	dado, flags uint32
	tempo, _    uint32
	extra       uintptr
}
type entradaTecla struct {
	tipo, _  uint32
	vk, scan uint16
	flags    uint32
	tempo, _ uint32
	extra    uintptr
	_        [8]byte
}

func enviarMouse(dx, dy int32, dado, flags uint32) bool {
	e := entradaMouse{dx: dx, dy: dy, dado: dado, flags: flags}
	r, _, _ := pSendInput.Call(1, uintptr(unsafe.Pointer(&e)), unsafe.Sizeof(e))
	return r == 1
}

func enviarTecla(vk, scan uint16, flags uint32) bool {
	e := entradaTecla{tipo: 1, vk: vk, scan: scan, flags: flags}
	r, _, _ := pSendInput.Call(1, uintptr(unsafe.Pointer(&e)), unsafe.Sizeof(e))
	return r == 1
}

func metrica(n uintptr) float64 {
	v, _, _ := pMetrics.Call(n)
	return float64(int32(v))
}

// mover recebe a posição dentro do monitor, de 0 a 1.
func mover(m monitor, x, y float64) bool {
	n := func(v float64, ini, tam int, vIni, vTam float64) int32 {
		p := float64(ini) + max(0, min(1, v))*float64(tam-1) - vIni
		return int32(math.Ceil(p * 65536 / max(vTam, 1)))
	}
	dx := n(x, m.X, m.W, metrica(76), metrica(78))
	dy := n(y, m.Y, m.H, metrica(77), metrica(79))
	return enviarMouse(dx, dy, 0, 0x8000|0x4000|0x0001)
}

func botao(b int, baixar bool) bool {
	fs := map[int][2]uint32{0: {0x2, 0x4}, 1: {0x20, 0x40}, 2: {0x8, 0x10}}
	f, ok := fs[b]
	if !ok {
		return true
	}
	if baixar {
		return enviarMouse(0, 0, 0, f[0])
	}
	return enviarMouse(0, 0, 0, f[1])
}

func roda(d int, horizontal bool) bool {
	d = max(-1200, min(1200, d))
	f := uint32(0x0800)
	if horizontal {
		f = 0x1000
	}
	return enviarMouse(0, 0, uint32(int32(d)), f)
}

func tecla(vk int, baixar bool) bool {
	if vk <= 0 || vk > 254 {
		return true
	}
	scan, _, _ := pMapVK.Call(uintptr(vk), 0)
	var f uint32
	switch {
	case vk >= 0x21 && vk <= 0x28, vk == 0x2D, vk == 0x2E, vk >= 0x5B && vk <= 0x5D, vk == 0x6F, vk == 0x2C:
		f = 1
	}
	if !baixar {
		f |= 2
	}
	return enviarTecla(uint16(vk), uint16(scan), f)
}

func digitar(s string) bool {
	ok := true
	for _, r := range s {
		switch r {
		case '\r':
		case '\n':
			ok = tecla(0x0D, true) && tecla(0x0D, false) && ok
		case '\t':
			ok = tecla(0x09, true) && tecla(0x09, false) && ok
		default:
			for _, u := range utf16.Encode([]rune{r}) {
				ok = enviarTecla(0, u, 4) && enviarTecla(0, u, 4|2) && ok
			}
		}
	}
	return ok
}
