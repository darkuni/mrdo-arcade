// Package dipui is the DIP switch screen: both banks drawn as they sit on
// the PCB, every switch clickable, every setting listed (click to step
// through it), and a RESET button.
package dipui

import (
	"fmt"
	"image"
	"image/color"

	"mrdo/internal/board"
	"mrdo/internal/stats"
	"mrdo/internal/video"
)

// Screen holds the DIP screen's state.
type Screen struct {
	B       *board.Board
	Open    bool
	Focus   int     // highlighted item: under the mouse, or moved to with keys / pad; -1 none
	BootDSW [2]byte // switch banks as they were at the last reset
	Frames  int
	Changed func()       // the switches were changed (save them)
	Say     func(string) // show a message
}

// Hit is a clickable area.
type Hit struct {
	R    video.Rect
	kind int // hitSwitch, hitField, hitReset, hitDefaults, hitClose
	bank int
	bit  int
	fld  int
}

const (
	hitSwitch = iota
	hitField
	hitReset
	hitDefaults
	hitClose
)

// DIP screen geometry (on the 384x216 canvas).
const (
	dipBankX = 14
	dipBank1 = 34
	dipBank2 = 112
	swW      = 10
	swH      = 22
)

// DipButton is the small button in the left bar that opens the screen.
var DipButton = video.Rect{X: 3, Y: video.LandH - 19, W: video.SideW - 7, H: 16}

var (
	pcbGreen  = color.RGBA{18, 60, 34, 255}
	dipRed    = color.RGBA{190, 30, 30, 255}
	dipSlot   = color.RGBA{70, 10, 10, 255}
	knob      = color.RGBA{245, 245, 235, 255}
	btnFace   = color.RGBA{50, 70, 55, 255}
	btnFocus  = color.RGBA{255, 220, 60, 255}
	resetFace = color.RGBA{170, 25, 25, 255}
)

// Hits lists the clickable areas.
func (a *Screen) Hits() []Hit {
	var hs []Hit
	for bank, by := range []int{dipBank1, dipBank2} {
		for n := 1; n <= 8; n++ { // switch numbers as printed, 1 at the left
			bit := 8 - n
			// the whole column is clickable: no gaps between switches, from
			// the top of the red body down to the switch number
			x := dipBankX + 5 + (n-1)*(swW+2)
			w := swW + 2
			if n == 1 {
				x, w = dipBankX, w+5
			}
			if n == 8 {
				w += 5
			}
			hs = append(hs, Hit{R: video.Rect{X: x, Y: by + 4, W: w, H: swH + 16}, kind: hitSwitch, bank: bank, bit: bit})
		}
	}
	for i := range board.Fields {
		hs = append(hs, Hit{R: video.Rect{X: 136, Y: 34 + i*15, W: 236, H: 13}, kind: hitField, fld: i})
	}
	hs = append(hs,
		Hit{R: video.Rect{X: dipBankX, Y: 164, W: 112, H: 18}, kind: hitReset},
		Hit{R: video.Rect{X: dipBankX, Y: 188, W: 54, H: 14}, kind: hitDefaults},
		Hit{R: video.Rect{X: dipBankX + 58, Y: 188, W: 54, H: 14}, kind: hitClose},
	)
	return hs
}

func (a *Screen) bankVal(bank int) byte {
	if bank == 0 {
		return a.B.DSW1
	}
	return a.B.DSW2
}

func (a *Screen) setBank(bank int, v byte) {
	if bank == 0 {
		a.B.DSW1 = v
	} else {
		a.B.DSW2 = v
	}
	if a.Changed != nil {
		a.Changed()
	}
}

// Click performs the action of hit h.
func (a *Screen) Click(h Hit) {
	switch h.kind {
	case hitSwitch:
		a.setBank(h.bank, a.bankVal(h.bank)^byte(1<<h.bit))
	case hitField:
		f := board.Fields[h.fld]
		v := a.bankVal(f.Bank)
		next := f.Settings[0].Value
		for i, s := range f.Settings {
			if v&f.Mask == s.Value {
				next = f.Settings[(i+1)%len(f.Settings)].Value
				break
			}
		}
		a.setBank(f.Bank, v&^f.Mask|next)
	case hitReset:
		a.Reset()
	case hitDefaults:
		a.B.DSW1, a.B.DSW2 = board.DefaultDSW1, board.DefaultDSW2
		if a.Changed != nil {
			a.Changed()
		}
		a.Say("FACTORY SETTINGS")
	case hitClose:
		a.Open = false
	}
}

// Reset resets the machine and remembers the switches it started with.
func (a *Screen) Reset() {
	a.B.Reset()
	a.BootDSW = [2]byte{a.B.DSW1, a.B.DSW2}
	a.Say("MACHINE RESET")
}

func box(dst *image.RGBA, r video.Rect, fill, edge color.RGBA) {
	video.Fill(dst, r, fill)
	outline(dst, r, edge)
}

func outline(dst *image.RGBA, r video.Rect, edge color.RGBA) {
	for x := r.X; x < r.X+r.W; x++ {
		dst.SetRGBA(x, r.Y, edge)
		dst.SetRGBA(x, r.Y+r.H-1, edge)
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		dst.SetRGBA(r.X, y, edge)
		dst.SetRGBA(r.X+r.W-1, y, edge)
	}
}

func centred(dst *image.RGBA, r video.Rect, s string, c color.RGBA, scale int) {
	stats.DrawText(dst, r.X+(r.W-stats.TextWidth(s, scale))/2, r.Y+(r.H-5*scale)/2, s, c, scale)
}

// In reports whether (x, y) is inside r.
// slot is where switch n of a bank is drawn.
func slot(bank, n int) video.Rect {
	by := dipBank1
	if bank == 1 {
		by = dipBank2
	}
	return video.Rect{X: dipBankX + 6 + (n-1)*(swW+2), Y: by + 8, W: swW, H: swH}
}

// At returns the index of the item at canvas position (x, y), or -1.
func (a *Screen) At(x, y int) int {
	for i, h := range a.Hits() {
		if In(h.R, x, y) {
			return i
		}
	}
	return -1
}

func In(r video.Rect, x, y int) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

// Draw draws the DIP switch screen over the canvas.
func (a *Screen) Draw(dst *image.RGBA) {
	video.Fill(dst, video.Rect{X: 0, Y: 0, W: video.LandW, H: video.LandH}, pcbGreen)
	stats.DrawText(dst, dipBankX, 8, "MR. DO! DIP SWITCHES", stats.ColHot, 2)
	stats.DrawText(dst, dipBankX, 22, "CLICK A SWITCH OR A SETTING. THE GAME READS THEM AT START UP, SO PRESS RESET.", stats.ColDim, 1)
	hs := a.Hits()
	focus := -1
	if a.Focus >= 0 && a.Focus < len(hs) {
		focus = a.Focus
	}
	for bank, by := range []int{dipBank1, dipBank2} {
		v := a.bankVal(bank)
		body := video.Rect{X: dipBankX, Y: by + 4, W: 8*(swW+2) + 10, H: swH + 8}
		box(dst, body, dipRed, color.RGBA{120, 15, 15, 255})
		stats.DrawText(dst, body.X+body.W+4, by+6, "ON", knob, 1)
		stats.DrawText(dst, body.X+body.W+4, by+swH+4, "OFF", stats.ColDim, 1)
		stats.DrawText(dst, dipBankX, by-4, fmt.Sprintf("SW%d  (DSW%d %02X)", bank+1, bank+1, v), stats.ColValue, 1)
		if v != a.BootDSW[bank] {
			stats.DrawText(dst, dipBankX+64, by-4, "CHANGED", stats.ColRed, 1)
		}
		for n := 1; n <= 8; n++ {
			bit := 8 - n
			r := slot(bank, n)
			video.Fill(dst, r, dipSlot)
			on := v>>bit&1 == 0 // active low: ON grounds the bit
			k := video.Rect{X: r.X + 2, Y: r.Y + swH - 11, W: r.W - 4, H: 9}
			if on {
				k.Y = r.Y + 2
			}
			video.Fill(dst, k, knob)
			stats.DrawText(dst, r.X+4, body.Y+body.H+2, fmt.Sprint(n), stats.ColValue, 1)
			if bank*8+n-1 == focus {
				outline(dst, video.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}, btnFocus)
			}
		}
	}
	// the settings list
	for i, f := range board.Fields {
		h := hs[16+i]
		face := btnFace
		edge := color.RGBA{80, 110, 85, 255}
		if 16+i == focus {
			edge = btnFocus
		}
		v := a.bankVal(f.Bank)
		box(dst, h.R, face, edge)
		lo, hi := 8, 1
		for bit := 0; bit < 8; bit++ {
			if f.Mask>>bit&1 != 0 {
				n := board.SwitchNumber(bit)
				if n < lo {
					lo = n
				}
				if n > hi {
					hi = n
				}
			}
		}
		where := fmt.Sprintf("SW%d-%d", f.Bank+1, lo)
		if hi != lo {
			where += fmt.Sprintf(",%d", hi)
			if hi-lo > 1 {
				where = fmt.Sprintf("SW%d-%d..%d", f.Bank+1, lo, hi)
			}
		}
		stats.DrawText(dst, h.R.X+4, h.R.Y+4, f.Name, stats.ColLabel, 1)
		stats.DrawText(dst, h.R.X+56, h.R.Y+4, where, stats.ColDim, 1)
		val := f.Describe(v)
		col := stats.ColValue
		if f.Name == "RACK TEST" && v&f.Mask == 0 {
			col = stats.ColRed
		}
		stats.DrawText(dst, h.R.X+h.R.W-4-stats.TextWidth(val, 1), h.R.Y+4, val, col, 1)
	}
	// buttons
	rs := hs[len(hs)-3]
	box(dst, rs.R, resetFace, ifFocus(len(hs)-3 == focus, color.RGBA{255, 120, 120, 255}))
	centred(dst, rs.R, "RESET", knob, 2)
	changed := a.B.DSW1 != a.BootDSW[0] || a.B.DSW2 != a.BootDSW[1]
	if changed && a.Frames/20%2 == 0 {
		stats.DrawText(dst, rs.R.X, rs.R.Y-8, "RESET TO APPLY CHANGES", stats.ColRed, 1)
	}
	df := hs[len(hs)-2]
	box(dst, df.R, btnFace, ifFocus(len(hs)-2 == focus, color.RGBA{80, 110, 85, 255}))
	centred(dst, df.R, "DEFAULTS", stats.ColValue, 1)
	cl := hs[len(hs)-1]
	box(dst, cl.R, btnFace, ifFocus(len(hs)-1 == focus, color.RGBA{80, 110, 85, 255}))
	centred(dst, cl.R, "CLOSE", stats.ColValue, 1)
	stats.DrawText(dst, 136, 160, "TAB OR ESC CLOSES. F3 RESETS ANY TIME.", stats.ColDim, 1)
	stats.DrawText(dst, 136, 168, "GAMEPAD: D-PAD MOVES, A CHANGES, B CLOSES.", stats.ColDim, 1)
	stats.DrawText(dst, 136, 184, "SWITCH SETTINGS FROM MAME'S MRDO DRIVER.", stats.ColDim, 1)
	stats.DrawText(dst, 136, 192, "THEY ARE SAVED WITH YOUR SETTINGS.", stats.ColDim, 1)
}

func ifFocus(f bool, normal color.RGBA) color.RGBA {
	if f {
		return btnFocus
	}
	return normal
}

// DrawButton draws the DIP SWITCHES button in the left bar.
// While a game is being played the button is greyed out and does nothing:
// a switch change needs a reset, which would end the game.
func (a *Screen) DrawButton(dst *image.RGBA, hover, inGame bool) {
	label := "DIP SWITCHES"
	if a.B.DSW1 != board.DefaultDSW1 || a.B.DSW2 != board.DefaultDSW2 {
		label = "DIP SWITCHES *"
	}
	if inGame {
		box(dst, DipButton, color.RGBA{22, 26, 22, 255}, color.RGBA{45, 52, 45, 255})
		centred(dst, DipButton, label, color.RGBA{70, 78, 70, 255}, 1)
		return
	}
	edge := color.RGBA{80, 110, 85, 255}
	if hover {
		edge = btnFocus
	}
	box(dst, DipButton, btnFace, edge)
	centred(dst, DipButton, label, stats.ColValue, 1)
}
