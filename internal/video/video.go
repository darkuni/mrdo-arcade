// Package video turns the board's 256x256 frame into the pictures the player
// sees: the original upright (portrait) screen or the widescreen layout.
package video

import (
	"image"
	"image/color"
)

// Upright picture: the visible 240x192 of the board, turned 90 degrees
// (MAME ROT270), so 192 wide and 240 tall.
const (
	ScreenW = 192
	ScreenH = 240
)

// Upright converts a board frame (colour indices) into the upright picture.
func Upright(dst *image.RGBA, frame []byte, pal *[256]color.RGBA) {
	for oy := 0; oy < ScreenH; oy++ {
		x := 247 - oy
		do := oy * dst.Stride
		for ox := 0; ox < ScreenW; ox++ {
			c := pal[frame[(ox+32)*256+x]]
			dst.Pix[do], dst.Pix[do+1], dst.Pix[do+2], dst.Pix[do+3] = c.R, c.G, c.B, 255
			do += 4
		}
	}
}

// Widescreen layout: the 192x208 play field (upright rows 16..223) sits in
// the middle of a 384x216 (16:9) canvas; the HUD rows the cabinet shows
// above and below it move into the two 96 pixel side bars.
const (
	LandW    = 384
	LandH    = 216
	SideW    = 96
	FieldTop = 16 // first play-field row of the upright picture
	FieldH   = 208
	FieldY   = (LandH - FieldH) / 2
	RightX   = SideW + ScreenW
)

type Rect struct{ X, Y, W, H int }

// HUD pieces of the upright picture.
var (
	HudP1    = Rect{0, 0, 60, 16}     // 1ST and score
	HudExtra = Rect{60, 0, 74, 16}    // the EXTRA letters box
	HudP2    = Rect{134, 0, 58, 16}   // 2ND and score
	HudLives = Rect{0, 224, 100, 16}  // reserve Mr. Do's
	HudScene = Rect{100, 224, 92, 16} // SCENE and TOP
)

// Blit copies src rectangle r to (dx, dy) in dst.
func Blit(dst, src *image.RGBA, r Rect, dx, dy int) {
	for y := 0; y < r.H; y++ {
		so := src.PixOffset(r.X, r.Y+y)
		do := dst.PixOffset(dx, dy+y)
		copy(dst.Pix[do:do+r.W*4], src.Pix[so:so+r.W*4])
	}
}

// Fill paints a rectangle.
func Fill(dst *image.RGBA, r Rect, c color.RGBA) {
	for y := r.Y; y < r.Y+r.H; y++ {
		o := dst.PixOffset(r.X, y)
		for x := 0; x < r.W; x++ {
			dst.Pix[o+4*x], dst.Pix[o+4*x+1], dst.Pix[o+4*x+2], dst.Pix[o+4*x+3] = c.R, c.G, c.B, c.A
		}
	}
}

var (
	black   = color.RGBA{0, 0, 0, 255}
	divider = color.RGBA{40, 60, 40, 255}
)

// clipBlit copies src rectangle r to (dx, dy), keeping it inside x0 .. x1-1.
func clipBlit(dst, src *image.RGBA, r Rect, dx, dy, x0, x1 int) {
	if dx < x0 {
		r.X += x0 - dx
		r.W -= x0 - dx
		dx = x0
	}
	if dx+r.W > x1 {
		r.W = x1 - dx
	}
	if r.W > 0 {
		Blit(dst, src, r, dx, dy)
	}
}

// Landscape builds the widescreen picture from the upright one. hud is the
// upright picture without sprites, where most read-outs are taken from (so
// nothing from the field rides along); the EXTRA box is taken from up.
func Landscape(dst, up, hud *image.RGBA) {
	Fill(dst, Rect{0, 0, LandW, LandH}, black)
	Blit(dst, up, Rect{0, FieldTop, ScreenW, FieldH}, SideW, FieldY)
	// left bar: player 1 and the reserve Mr. Do's
	clipBlit(dst, hud, HudP1, 4, 6, 0, SideW-2)
	clipBlit(dst, hud, HudLives, 2, 24, 0, SideW-2)
	// right bar: EXTRA, player 2, scene and top score
	// the EXTRA box comes from the full picture: the alphamonster that cycles
	// along the letters (the letter it is on is the one it will carry) is a
	// sprite drawn over the box
	clipBlit(dst, up, HudExtra, RightX+11, 6, RightX+2, LandW)
	clipBlit(dst, hud, HudP2, RightX+20, 24, RightX+2, LandW)
	clipBlit(dst, hud, HudScene, RightX+2, LandH-20, RightX+2, LandW)
	for y := 0; y < LandH; y++ {
		dst.SetRGBA(SideW-1, y, divider)
		dst.SetRGBA(RightX, y, divider)
	}
}
