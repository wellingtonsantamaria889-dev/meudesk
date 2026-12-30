package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"sync"
)

const lado = 128

// tela guarda pixels BGRA, linha a linha.
type tela struct {
	w, h int
	pix  []byte
}

// mudancas devolve os retângulos que diferem entre as duas telas.
func mudancas(antes, agora *tela) []image.Rectangle {
	tudo := antes == nil || antes.w != agora.w || antes.h != agora.h
	var saida []image.Rectangle
	for y := 0; y < agora.h; y += lado {
		y1 := min(y+lado, agora.h)
		inicio := -1
		for x := 0; x < agora.w; x += lado {
			x1 := min(x+lado, agora.w)
			mudou := tudo
			for l := y; l < y1 && !mudou; l++ {
				a, b := (l*agora.w+x)*4, (l*agora.w+x1)*4
				mudou = !bytes.Equal(antes.pix[a:b], agora.pix[a:b])
			}
			if mudou && inicio < 0 {
				inicio = x
			}
			if !mudou && inicio >= 0 {
				saida = append(saida, image.Rect(inicio, y, x, y1))
				inicio = -1
			}
		}
		if inicio >= 0 {
			saida = append(saida, image.Rect(inicio, y, agora.w, y1))
		}
	}
	return saida
}

// montarQuadro: largura, altura, quantidade; depois x, y, tamanho e JPEG de cada pedaço.
func montarQuadro(t *tela, rs []image.Rectangle, qualidade int) []byte {
	partes := make([][]byte, len(rs))
	var wg sync.WaitGroup
	for i, r := range rs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			img := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
			for l := 0; l < r.Dy(); l++ {
				o := t.pix[((r.Min.Y+l)*t.w+r.Min.X)*4:]
				d := img.Pix[l*img.Stride : l*img.Stride+r.Dx()*4]
				for p := 0; p < len(d); p += 4 {
					d[p], d[p+1], d[p+2], d[p+3] = o[p+2], o[p+1], o[p], 255
				}
			}
			var b bytes.Buffer
			jpeg.Encode(&b, img, &jpeg.Options{Quality: qualidade})
			partes[i] = b.Bytes()
		}()
	}
	wg.Wait()
	var s bytes.Buffer
	u16 := func(v int) { binary.Write(&s, binary.BigEndian, uint16(v)) }
	u16(t.w)
	u16(t.h)
	u16(len(rs))
	for i, r := range rs {
		u16(r.Min.X)
		u16(r.Min.Y)
		binary.Write(&s, binary.BigEndian, uint32(len(partes[i])))
		s.Write(partes[i])
	}
	return s.Bytes()
}
