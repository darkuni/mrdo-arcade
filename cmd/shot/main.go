// shot runs the game headless with a little random play and writes PNGs of
// the widescreen picture (with the Mr. Do!+ panels) and of the DIP switch
// screen: shot <rom.zip> <out-prefix> <frames...>
package main

import (
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"os"
	"strconv"

	"github.com/darkuni/mrdo-arcade/internal/assets"
	"github.com/darkuni/mrdo-arcade/internal/board"
	"github.com/darkuni/mrdo-arcade/internal/dipui"
	"github.com/darkuni/mrdo-arcade/internal/stats"
	"github.com/darkuni/mrdo-arcade/internal/video"
)

func save(img image.Image, name string) {
	o, _ := os.Create(name)
	png.Encode(o, img)
	o.Close()
}

func main() {
	roms, err := assets.Load(os.Args[1])
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	b := board.New(roms)
	tr := stats.New()
	tr.Attach(b)
	dip := dipui.New(board.DIPSpec, func(i int) byte { return [2]byte{b.DSW1, b.DSW2}[i] }, func(i int, v byte) {
		if i == 0 {
			b.DSW1 = v
		} else {
			b.DSW2 = v
		}
	})
	want := map[int]bool{}
	last := 0
	for _, a := range os.Args[3:] {
		n, _ := strconv.Atoi(a)
		want[n] = true
		if n > last {
			last = n
		}
	}
	up := image.NewRGBA(image.Rect(0, 0, video.ScreenW, video.ScreenH))
	hud := image.NewRGBA(image.Rect(0, 0, video.ScreenW, video.ScreenH))
	land := image.NewRGBA(image.Rect(0, 0, video.LandW, video.LandH))
	r := rand.New(rand.NewSource(11))
	dirs := []byte{board.JoyLeft, board.JoyRight, board.JoyUp, board.JoyDown}
	dir := byte(0)
	for f := 1; f <= last; f++ {
		p1, p2 := byte(0xff), byte(0xff)
		switch {
		case f >= 100 && f < 104:
			p2 &^= board.Coin1
		case f >= 140 && f < 144:
			p1 &^= board.Start1
		case f > 200:
			if f%24 == 0 {
				dir = dirs[r.Intn(4)]
			}
			p1 &^= dir
			if r.Intn(40) == 0 {
				p1 &^= board.JoyFire
			}
		}
		b.P1, b.P2 = p1, p2|0x1f
		b.RunFrame()
		b.DrainSamples()
		tr.Frame()
		if want[f] {
			pal := b.Palette()
			video.Upright(up, b.Frame[:], pal)
			video.Upright(hud, b.Tiles[:], pal)
			video.Landscape(land, up, hud)
			stats.DrawPanels(land, tr)
			dip.DrawButton(land, dipui.Rect{X: 3, Y: video.LandH - 19, W: video.SideW - 7, H: 16}, false, tr.Active)
			save(land, fmt.Sprintf("%s%05d.png", os.Args[2], f))
		}
	}
	// the DIP screen with a couple of changes made, focus on RESET
	b.DSW1 = 0x5f                           // 5 lives
	b.DSW2 = 0x0f                           // coin A free play
	dip.Focus = dip.At(14+5+3*12+1, 112+30) // switch 4 of SW2
	dip.Draw(land)
	save(land, os.Args[2]+"dips.png")
}
