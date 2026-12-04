package board

import "image/color"

// decode builds the palette and pre-decodes every character and sprite.
func (b *Board) decode() {
	// resistor network weights (MAME palette_init)
	const r1, r2, r3, r4, pull, potadjust = 150.0, 120.0, 100.0, 75.0, 220.0, 0.7
	var pot [16]float64
	var weight [16]int
	for i := 15; i >= 0; i-- {
		par := 0.0
		if i&1 != 0 {
			par += 1 / r1
		}
		if i&2 != 0 {
			par += 1 / r2
		}
		if i&4 != 0 {
			par += 1 / r3
		}
		if i&8 != 0 {
			par += 1 / r4
		}
		if par != 0 {
			par = 1 / par
			pot[i] = pull/(pull+par) - potadjust
		}
		weight[i] = int(float32(0xff) * float32(pot[i]) / float32(pot[15]))
		if weight[i] < 0 {
			weight[i] = 0
		}
	}
	p := b.roms.PROMs
	for i := 0; i < 256; i++ {
		a1 := (i>>3)&0x1c + i&3 + 0x20
		a2 := i&0x1c + i&3
		comp := func(sh uint) uint8 {
			b0 := int(p[a1]>>sh) & 3
			b2 := int(p[a2]>>sh) & 3
			return uint8(weight[b0+b2<<2])
		}
		b.pal[i] = color.RGBA{comp(0), comp(2), comp(4), 255}
	}
	for i := 0; i < 64; i++ {
		e := p[0x40+i&0x1f]
		if i&0x20 != 0 {
			e >>= 4
		} else {
			e &= 0x0f
		}
		b.sprLUT[i] = e + (e&0x0c)<<3
	}
	// characters: 2 planes, plane 0 (high bit) in the first half of the
	// region, x = 0 is bit 0 of each row byte
	chars := func(src []byte, dst *[512][64]byte) {
		for t := 0; t < 512; t++ {
			for y := 0; y < 8; y++ {
				h := src[t*8+y]
				l := src[0x1000+t*8+y]
				for x := 0; x < 8; x++ {
					dst[t][y*8+x] = (h>>x&1)<<1 | l>>x&1
				}
			}
		}
	}
	chars(b.roms.FG, &b.fgTiles)
	chars(b.roms.BG, &b.bgTiles)
	// sprites: 16x16, 64 bytes, planes at bit offsets 4 (high) and 0
	bit := func(base, off int) byte {
		return b.roms.Spr[base+off/8] >> (7 - off%8) & 1
	}
	for s := 0; s < 128; s++ {
		base := s * 64
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				xo := (x/4)*8 + 3 - x%4
				off := y*32 + xo
				b.sprites[s][y*16+x] = bit(base, off+4)<<1 | bit(base, off)
			}
		}
	}
}

// Palette returns the 256 colours the colour indices in Frame refer to.
func (b *Board) Palette() *[256]color.RGBA { return &b.pal }

// render draws the frame the way the board shows it: background layer
// (scrolled), foreground layer, then sprites, sprite 0 on top.
func (b *Board) render() {
	f := &b.Frame
	for i := range f {
		f[i] = 0
	}
	b.layer(&b.BGRAM, &b.bgTiles, int(b.ScrollX), int(b.ScrollY))
	b.layer(&b.FGRAM, &b.fgTiles, 0, 0)
	b.Tiles = b.Frame
	for offs := 0x100 - 4; offs >= 0; offs -= 4 {
		s := b.SprRAM[offs : offs+4]
		if s[1] == 0 {
			continue
		}
		code := int(s[0]) & 0x7f
		col := int(s[2] & 0x0f)
		fx, fy := s[2]&0x10 != 0, s[2]&0x20 != 0
		sx, sy := int(s[3]), 256-int(s[1])
		gfx := &b.sprites[code]
		for y := 0; y < 16; y++ {
			py := sy + y
			if py < 0 || py > 255 {
				continue
			}
			gy := y
			if fy {
				gy = 15 - y
			}
			for x := 0; x < 16; x++ {
				px := sx + x
				if px > 255 {
					break
				}
				gx := x
				if fx {
					gx = 15 - x
				}
				v := gfx[gy*16+gx]
				if v == 0 {
					continue
				}
				f[py*256+px] = b.sprLUT[col*4+int(v)]
			}
		}
	}
}

// layer draws one 32x32 character layer. Pen 0 is transparent unless the
// tile's attribute has bit 6 set (MAME's TILE_FORCE_LAYER0: opaque).
func (b *Board) layer(vram *[0x800]byte, tiles *[512][64]byte, scx, scy int) {
	f := &b.Frame
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			tx, ty := x, y
			if b.Flip {
				tx, ty = 255-x, 255-y
			}
			tx = (tx + scx) & 255
			ty = (ty + scy) & 255
			idx := (ty>>3)*32 + tx>>3
			attr := vram[idx]
			code := int(vram[idx+0x400]) + int(attr&0x80)<<1
			v := tiles[code][(ty&7)*8+tx&7]
			if v == 0 && attr&0x40 == 0 {
				continue
			}
			f[y*256+x] = (attr&0x3f)*4 + v
		}
	}
}
