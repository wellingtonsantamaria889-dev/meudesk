//go:build windows

package main

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	pRegClass   = user32.NewProc("RegisterClassExW")
	pCreateWin  = user32.NewProc("CreateWindowExW")
	pDefProc    = user32.NewProc("DefWindowProcW")
	pGetMsg     = user32.NewProc("GetMessageW")
	pTransMsg   = user32.NewProc("TranslateMessage")
	pDispMsg    = user32.NewProc("DispatchMessageW")
	pIsDlgMsg   = user32.NewProc("IsDialogMessageW")
	pPostMsg    = user32.NewProc("PostMessageW")
	pSendMsg    = user32.NewProc("SendMessageW")
	pPostQuit   = user32.NewProc("PostQuitMessage")
	pDestroy    = user32.NewProc("DestroyWindow")
	pShowWin    = user32.NewProc("ShowWindow")
	pInval      = user32.NewProc("InvalidateRect")
	pBeginPaint = user32.NewProc("BeginPaint")
	pEndPaint   = user32.NewProc("EndPaint")
	pFillRect   = user32.NewProc("FillRect")
	pDrawText   = user32.NewProc("DrawTextW")
	pDrawIcon   = user32.NewProc("DrawIconEx")
	pLoadImage  = user32.NewProc("LoadImageW")
	pLoadCursor = user32.NewProc("LoadCursorW")
	pSetTitle   = user32.NewProc("SetWindowTextW")
	pSetPos     = user32.NewProc("SetWindowPos")
	pAdjust     = user32.NewProc("AdjustWindowRectEx")
	pClientRect = user32.NewProc("GetClientRect")
	pMsgBox     = user32.NewProc("MessageBoxW")
	pDpiWin     = user32.NewProc("GetDpiForWindow")
	pFindWin    = user32.NewProc("FindWindowW")
	pSetFore    = user32.NewProc("SetForegroundWindow")
	pBrush      = gdi32.NewProc("CreateSolidBrush")
	pFont       = gdi32.NewProc("CreateFontW")
	pTextColor  = gdi32.NewProc("SetTextColor")
	pBkMode     = gdi32.NewProc("SetBkMode")
	pEllipse    = gdi32.NewProc("Ellipse")
	pStock      = gdi32.NewProc("GetStockObject")
	pMutex      = kernel32.NewProc("CreateMutexW")
	pModule     = kernel32.NewProc("GetModuleHandleW")
)

const (
	larguraJan = 470
	alturaJan  = 292
	classeJan  = "MeuDeskJanela"

	corTinta   = 0x2C2118 // BGR
	corFundo   = 0xFFFFFF
	corTexto   = 0x2C2118
	corSuave   = 0x6E6054
	corVerde   = 0x526B0F
	corAmbar   = 0x0A6FC2
	corCinza   = 0xA89C90
	corLegenda = 0xD8CFC6
)

type botaoJan struct {
	texto string
	acao  func()
}

type janela struct {
	mu       sync.Mutex
	h        uintptr
	papel    string
	estado   string
	detalhe  string
	cor      uint32
	botoes   []botaoJan
	hb       []uintptr
	fontes   [3]uintptr
	dpi      int
	icone    uintptr
	aoFechar func() bool
}

type classeEx struct {
	tam, estilo         uint32
	proc                uintptr
	extraC, extraJ      int32
	inst, icone, cursor uintptr
	fundo               uintptr
	menu, nome          *uint16
	iconePeq            uintptr
}

type mensagem struct {
	h     uintptr
	m     uint32
	w, l  uintptr
	tempo uint32
	x, y  int32
	_     uint32
}

type pintura struct {
	dc     uintptr
	apagar int32
	r      retangulo
	_, _   int32
	_      [32]byte
}

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr(s string) uintptr { return uintptr(unsafe.Pointer(u16(s))) }

func caixa(h uintptr, texto string, tipo uintptr) int {
	r, _, _ := pMsgBox.Call(h, ptr(texto), ptr("MeuDesk"), tipo)
	return int(r)
}

func (j *janela) px(v int) int32 { return int32(v * j.dpi / 96) }

func (j *janela) definir(cor uint32, estado, detalhe string) {
	j.mu.Lock()
	j.cor, j.estado, j.detalhe = cor, estado, detalhe
	h := j.h
	j.mu.Unlock()
	if h != 0 {
		pPostMsg.Call(h, 0x8001, 0, 0)
	}
}

func (j *janela) escalar() {
	for _, f := range j.fontes {
		if f != 0 {
			pDelObj.Call(f)
		}
	}
	for i, d := range [][2]int{{15, 400}, {21, 600}, {18, 600}} {
		j.fontes[i], _, _ = pFont.Call(uintptr(-j.px(d[0])), 0, 0, 0, uintptr(d[1]), 0, 0, 0, 1, 0, 0, 5, 0, ptr("Segoe UI"))
	}
	x := 24
	for i, b := range j.hb {
		w := 40 + 8*len([]rune(j.botoes[i].texto))
		pSetPos.Call(b, 0, uintptr(j.px(x)), uintptr(j.px(alturaJan-54)), uintptr(j.px(w)), uintptr(j.px(32)), 0x14)
		pSendMsg.Call(b, 0x30, j.fontes[0], 1)
		x += w + 10
	}
}

func (j *janela) texto(dc uintptr, fonte int, cor uint32, s string, e, c, d, b int, op uintptr) {
	pSelect.Call(dc, j.fontes[fonte])
	pTextColor.Call(dc, uintptr(cor))
	r := retangulo{j.px(e), j.px(c), j.px(d), j.px(b)}
	pDrawText.Call(dc, ptr(s), ^uintptr(0), uintptr(unsafe.Pointer(&r)), op|0x800)
}

func (j *janela) pintar() {
	var p pintura
	dc, _, _ := pBeginPaint.Call(j.h, uintptr(unsafe.Pointer(&p)))
	defer pEndPaint.Call(j.h, uintptr(unsafe.Pointer(&p)))
	j.mu.Lock()
	cor, estado, detalhe := j.cor, j.estado, j.detalhe
	j.mu.Unlock()
	bloco := func(c uint32, e, t, d, b int) {
		br, _, _ := pBrush.Call(uintptr(c))
		r := retangulo{j.px(e), j.px(t), j.px(d), j.px(b)}
		pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), br)
		pDelObj.Call(br)
	}
	pBkMode.Call(dc, 1)
	bloco(corTinta, 0, 0, larguraJan+2, 72)
	bloco(corFundo, 0, 72, larguraJan+2, alturaJan+2)
	pDrawIcon.Call(dc, uintptr(j.px(24)), uintptr(j.px(18)), j.icone, uintptr(j.px(36)), uintptr(j.px(36)), 0, 0, 3)
	j.texto(dc, 1, 0xFFFFFF, "MeuDesk", 74, 12, 300, 40, 0x20)
	j.texto(dc, 0, corLegenda, j.papel, 74, 39, larguraJan-20, 62, 0x20)
	br, _, _ := pBrush.Call(uintptr(cor))
	pen, _, _ := pStock.Call(8)
	ab, _, _ := pSelect.Call(dc, br)
	ap, _, _ := pSelect.Call(dc, pen)
	pEllipse.Call(dc, uintptr(j.px(24)), uintptr(j.px(101)), uintptr(j.px(37)), uintptr(j.px(114)))
	pSelect.Call(dc, ab)
	pSelect.Call(dc, ap)
	pDelObj.Call(br)
	j.texto(dc, 2, corTexto, estado, 48, 94, larguraJan-20, 122, 0x20|0x8000)
	j.texto(dc, 0, corSuave, detalhe, 48, 126, larguraJan-24, alturaJan-62, 0x10)
}

func (j *janela) proc(h, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case 0x0F: // WM_PAINT
		j.pintar()
		return 0
	case 0x14: // WM_ERASEBKGND
		return 1
	case 0x8001:
		j.mu.Lock()
		t := "MeuDesk - " + j.estado
		j.mu.Unlock()
		pSetTitle.Call(h, ptr(t))
		pInval.Call(h, 0, 0)
		return 0
	case 0x111: // WM_COMMAND
		if i := int(w&0xFFFF) - 100; i >= 0 && i < len(j.botoes) && w>>16 == 0 {
			j.botoes[i].acao()
			return 0
		}
	case 0x2E0: // WM_DPICHANGED
		j.dpi = int(w & 0xFFFF)
		r := (*retangulo)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
		pSetPos.Call(h, 0, uintptr(r.E), uintptr(r.C), uintptr(r.D-r.E), uintptr(r.B-r.C), 0x14)
		j.escalar()
		pInval.Call(h, 0, 0)
		return 0
	case 0x10: // WM_CLOSE
		if j.aoFechar == nil || j.aoFechar() {
			pDestroy.Call(h)
		}
		return 0
	case 0x02:
		pPostQuit.Call(0)
		return 0
	}
	r, _, _ := pDefProc.Call(h, m, w, l)
	return r
}

// focarExistente traz para a frente um MeuDesk já aberto com o mesmo papel.
func focarExistente() {
	if h, _, _ := pFindWin.Call(ptr(classeJan), 0); h != 0 {
		pShowWin.Call(h, 9)
		pSetFore.Call(h)
	}
}

// primeiraVez é falso se este programa já estiver aberto neste computador.
func primeiraVez(nome string) bool {
	_, _, err := pMutex.Call(0, 0, ptr(nome))
	return err != syscall.Errno(183) // ERROR_ALREADY_EXISTS
}

// rodar cria a janela e fica nela até o usuário fechar. Chamar na thread principal.
func (j *janela) rodar(pronta func()) {
	runtime.LockOSThread()
	inst, _, _ := pModule.Call(0)
	j.icone, _, _ = pLoadImage.Call(inst, 1, 1, 64, 64, 0)
	peq, _, _ := pLoadImage.Call(inst, 1, 1, 16, 16, 0)
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	c := classeEx{inst: inst, icone: j.icone, iconePeq: peq, cursor: cursor, nome: u16(classeJan), proc: syscall.NewCallback(j.proc)}
	c.tam = uint32(unsafe.Sizeof(c))
	pRegClass.Call(uintptr(unsafe.Pointer(&c)))
	const estilo = 0x00C00000 | 0x00080000 | 0x00020000 | 0x02000000 // título, menu, minimizar, sem pintar por cima dos botões
	j.dpi = 96
	j.h, _, _ = pCreateWin.Call(0x10000, ptr(classeJan), ptr("MeuDesk"), estilo, 0x80000000, 0x80000000, 100, 100, 0, 0, inst, 0)
	if j.h == 0 {
		caixa(0, "Não consegui abrir a janela do MeuDesk.", 0x10)
		return
	}
	if pDpiWin.Find() == nil {
		if d, _, _ := pDpiWin.Call(j.h); d != 0 {
			j.dpi = int(d)
		}
	}
	for i, b := range j.botoes {
		h, _, _ := pCreateWin.Call(0, ptr("BUTTON"), ptr(b.texto), 0x50010000, 0, 0, 10, 10, j.h, uintptr(100+i), inst, 0)
		j.hb = append(j.hb, h)
	}
	j.escalar()
	r := retangulo{0, 0, j.px(larguraJan), j.px(alturaJan)}
	pAdjust.Call(uintptr(unsafe.Pointer(&r)), estilo, 0, 0x10000)
	pSetPos.Call(j.h, 0, 0, 0, uintptr(r.D-r.E), uintptr(r.B-r.C), 0x16)
	pShowWin.Call(j.h, 1)
	pPostMsg.Call(j.h, 0x8001, 0, 0)
	go pronta()
	var m mensagem
	for {
		r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		if d, _, _ := pIsDlgMsg.Call(j.h, uintptr(unsafe.Pointer(&m))); d == 0 {
			pTransMsg.Call(uintptr(unsafe.Pointer(&m)))
			pDispMsg.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}
