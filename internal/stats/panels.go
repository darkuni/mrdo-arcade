package stats

import (
	"fmt"
	"image"
	"image/color"

	"github.com/darkuni/mrdo-arcade/internal/video"
)

var (
	ColLabel = color.RGBA{120, 220, 90, 255}
	ColValue = color.RGBA{255, 255, 255, 255}
	ColHot   = color.RGBA{255, 220, 60, 255}
	ColDim   = color.RGBA{120, 130, 120, 255}
	ColRed   = color.RGBA{235, 60, 50, 255}
	colDark  = color.RGBA{45, 55, 45, 255}
)

func num(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// bar draws a small progress bar, full = w pixels.
func bar(dst *image.RGBA, x, y, w int, frac float64, c color.RGBA) {
	video.Fill(dst, video.Rect{X: x, Y: y, W: w, H: 3}, colDark)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	if n := int(frac*float64(w) + 0.5); n > 0 {
		video.Fill(dst, video.Rect{X: x, Y: y, W: n, H: 3}, c)
	}
}

var extra = []string{"E", "X", "T", "R", "A"}

// DrawPanels draws the Mr. Do!+ read-outs in the side bars of the 384x216
// widescreen picture. They follow the player whose turn it is.
func DrawPanels(dst *image.RGBA, t *Tracker) {
	cur := t.Cur
	if !t.Active {
		cur = 0
	}
	game := &t.GameP[cur]

	// ---- left: this game ------------------------------------------------
	x, y := 5, 46
	head := "THIS GAME"
	if t.Active && t.Players > 1 {
		head = fmt.Sprintf("PLAYER %d STATS", cur+1)
	}
	DrawText(dst, x, y, head, ColHot, 1)
	y += 9
	DrawText(dst, x, y, "CHERRIES", ColLabel, 1)
	DrawText(dst, x, y+7, num(game.Cherries), ColValue, 2)
	y += 21
	line := func(label, value string, c color.RGBA) {
		DrawText(dst, x, y, label, ColDim, 1)
		DrawText(dst, video.SideW-6-TextWidth(value, 1), y, value, c, 1)
		y += 7
	}
	line("8 IN A ROW", num(game.Chains), ColValue)
	y += 2
	DrawText(dst, x, y, "BALL HITS", ColLabel, 1)
	DrawText(dst, video.SideW-6-TextWidth(num(game.BallKills), 2), y-1, num(game.BallKills), ColValue, 2)
	y += 13
	line(" MONSTERS", num(game.Monsters), ColValue)
	line(" BLUES", num(game.Blues), ColValue)
	line(" ALPHAS", num(game.Alphas), ColHot)
	y += 2
	line("APPLE CRUSH", num(game.Crushed), ColValue)
	line("BEST DROP", num(game.BestDrop), ColValue)
	line("FOOD", num(game.Foods), ColValue)
	line("DIAMONDS", num(game.Diamonds), ColHot)
	line("EXTRAS", num(game.Extras), ColHot)
	line("DEATHS", num(game.Deaths), ColRed)

	// ---- right: this scene, then all time ---------------------------------
	x, y = video.RightX+5, 46
	rw := video.LandW - x - 5
	rline := func(label, value string, c color.RGBA) {
		DrawText(dst, x, y, label, ColDim, 1)
		DrawText(dst, video.LandW-5-TextWidth(value, 1), y, value, c, 1)
		y += 7
	}
	DrawText(dst, x, y, "THIS SCENE", ColHot, 1)
	y += 9
	if t.Active {
		cl, ml := t.CherriesLeft(cur), t.MonstersLeft(cur)
		rline("CHERRIES LEFT", num(cl), ColValue)
		bar(dst, x, y-1, rw, 1-float64(cl)/40, ColRed)
		y += 4
		rline("MONSTERS LEFT", num(ml), ColValue)
		bar(dst, x, y-1, rw, 1-float64(ml)/6, ColLabel)
		y += 4
		// EXTRA letters, lit when collected
		lt := t.Letters(cur)
		DrawText(dst, x, y, "LETTERS", ColDim, 1)
		lx := video.LandW - 5 - TextWidth("E X T R A", 1)
		for i, s := range extra {
			c := colDark
			if lt>>(4-i)&1 != 0 {
				c = ColHot
			}
			DrawText(dst, lx+i*8, y, s, c, 1)
		}
		y += 9
	} else {
		DrawText(dst, x, y, "PRESS 5 FOR COIN", ColDim, 1)
		y += 7
		DrawText(dst, x, y, "1 OR 2 TO START", ColDim, 1)
		y += 18
	}
	y += 2
	all := t.Total()
	DrawText(dst, x, y, "ALL TIME", ColHot, 1)
	y += 9
	rline("GAMES", num(all.Games), ColValue)
	rline("BEST SCORE", num(all.BestScore), ColHot)
	rline("BEST SCENE", num(all.BestScene), ColValue)
	rline("SCENES CLEARED", num(all.Scenes), ColValue)
	rline(" BY CHERRIES", num(all.ByCherries), ColValue)
	rline(" BY MONSTERS", num(all.ByMonsters), ColValue)
	rline(" BY EXTRA", num(all.Extras), ColValue)
	rline(" BY DIAMOND", num(all.Diamonds), ColValue)
	rline("CHERRIES", num(all.Cherries), ColValue)
	rline("BALL HITS", num(all.BallKills), ColValue)
	rline("APPLE CRUSH", num(all.Crushed), ColValue)
	rline("BEST DROP", num(all.BestDrop), ColValue)
}

// DrawToast shows a short message at the bottom centre of a picture.
func DrawToast(dst *image.RGBA, s string) {
	b := dst.Bounds()
	w := TextWidth(s, 1)
	x := (b.Dx() - w) / 2
	y := b.Dy() - 30
	for yy := y - 3; yy < y+8; yy++ {
		for xx := x - 4; xx < x+w+4; xx++ {
			if image.Pt(xx, yy).In(b) {
				dst.SetRGBA(xx, yy, color.RGBA{0, 0, 0, 255})
			}
		}
	}
	DrawText(dst, x, y, s, ColHot, 1)
}
