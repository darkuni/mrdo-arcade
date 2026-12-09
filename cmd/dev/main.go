// dev is a headless development harness: it plays the game (scripted or
// random input), records work RAM every frame and writes upright PNGs.
//
//	dev -rom mrdo.zip -frames 20000 -seed 1 -rec ram.bin -shots 100,200 -out /tmp/d
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"os"
	"strconv"
	"strings"

	"github.com/darkuni/mrdo-arcade/internal/assets"
	"github.com/darkuni/mrdo-arcade/internal/board"
	"github.com/darkuni/mrdo-arcade/internal/stats"
	"github.com/darkuni/mrdo-arcade/internal/video"
)

func main() {
	rom := flag.String("rom", "mrdo.zip", "")
	frames := flag.Int("frames", 3000, "")
	seed := flag.Int64("seed", 1, "")
	rec := flag.String("rec", "", "")
	shots := flag.String("shots", "", "")
	out := flag.String("out", "/tmp/d", "")
	two := flag.Bool("two", false, "2 player game")
	every := flag.Int("every", 0, "coin+start again every n frames")
	wav := flag.String("wav", "", "write the audio to a WAV file")
	diamond := flag.Bool("diamond", false, "keep a forced diamond armed")
	dsw1 := flag.Int("dsw1", board.DefaultDSW1, "")
	flag.Parse()
	roms, err := assets.Load(*rom)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	b := board.New(roms)
	b.DSW1 = byte(*dsw1)
	want := map[int]bool{}
	for _, s := range strings.Split(*shots, ",") {
		if n, err := strconv.Atoi(s); err == nil {
			want[n] = true
		}
	}
	tr := stats.New()
	tr.Attach(b)
	if os.Getenv("PROBE") != "" {
		b.Watch(0x0664, 0x1fb8, 0x1a17, 0x76ea)
		inner := b.OnPC
		b.OnPC = func(pc uint16) {
			if pc == 0x0664 || pc == 0x1fb8 || pc == 0x1a17 || pc == 0x76ea {
				fmt.Printf("f%d %04x IY=%04x e000=%02x\n", b.Frames, pc, b.CPU().IY, b.Read(0xe000))
			}
			inner(pc)
		}
	}
	defer func() {
		fmt.Printf("players=%d\nP1 game %+v\nP1 life %+v\nP2 life %+v\n", tr.Players, tr.GameP[0], tr.LifeP[0], tr.LifeP[1])
	}()
	trace := map[string]int{}
	b.OnWrite = func(a uint16, v byte) {
		if a >= 0xe098 && a <= 0xe09a {
			c := b.CPU()
			sp := c.SP
			rd := func(x uint16) uint16 { return uint16(b.Read(x)) | uint16(b.Read(x+1))<<8 }
			trace[fmt.Sprintf("w%04x pc=%04x ret=%04x %04x %04x", a, c.PC, rd(sp), rd(sp+2), rd(sp+4))]++
		}
	}
	defer func() {
		for k, v := range trace {
			_, _ = k, v
		}
	}()
	var audioOut []float32
	defer func() {
		if *wav != "" {
			writeWav(*wav, audioOut)
		}
	}()
	var rf *os.File
	if *rec != "" {
		rf, _ = os.Create(*rec)
		defer rf.Close()
	}
	r := rand.New(rand.NewSource(*seed))
	dirs := []byte{board.JoyLeft, board.JoyRight, board.JoyUp, board.JoyDown}
	dir := byte(0)
	img := image.NewRGBA(image.Rect(0, 0, video.ScreenW, video.ScreenH))
	for f := 1; f <= *frames; f++ {
		p1, p2 := byte(0xff), byte(0xff)
		ph := f
		if *every > 0 {
			ph = f % *every
		}
		switch {
		case ph >= 100 && ph < 104, ph >= 110 && ph < 114:
			p2 &^= board.Coin1
		case ph >= 140 && ph < 144:
			if *two {
				p1 &^= board.Start2
			} else {
				p1 &^= board.Start1
			}
		case ph > 200:
			if f%24 == 0 {
				dir = dirs[r.Intn(4)]
			}
			p1 &^= dir
			p2 &^= dir
			if r.Intn(40) == 0 {
				p1 &^= board.JoyFire
				p2 &^= board.JoyFire
			}
		}
		b.P1, b.P2 = p1, p2
		b.RunFrame()
		if smp := b.DrainSamples(); *wav != "" {
			audioOut = append(audioOut, smp...)
		}
		tr.Frame()
		if *diamond {
			if b.Read(0xe309)&0x80 == 0 {
				b.ForceDiamond = true
			} else if f%60 == 0 {
				fmt.Printf("f%d diamond on field at %02x,%02x forced=%v\n", f, b.Read(0xe30a), b.Read(0xe30c), b.DiamondForced)
				if !want[f] && len(want) < 30 {
					want[f+1] = true
				}
			}
		}
		if os.Getenv("PROBE") != "" && f%50 == 0 {
			fmt.Printf("f%d e000=%02x L1=%d L2=%d S1=%d S2=%d sc=%d\n", f, b.Read(0xe000), tr.Lives(0), tr.Lives(1), tr.Score(0), tr.Score(1), tr.Scene(0))
		}
		if rf != nil {
			rf.Write(b.RAM[:])
		}
		if want[f] {
			video.Upright(img, b.Frame[:], b.Palette())
			o, _ := os.Create(fmt.Sprintf("%s%06d.png", *out, f))
			png.Encode(o, img)
			o.Close()
		}
	}
}

func writeWav(name string, s []float32) {
	f, _ := os.Create(name)
	defer f.Close()
	n := len(s) / 2
	h := make([]byte, 44)
	put32 := func(o int, v uint32) { h[o], h[o+1], h[o+2], h[o+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24) }
	copy(h, "RIFF")
	put32(4, uint32(36+n*2))
	copy(h[8:], "WAVEfmt ")
	put32(16, 16)
	h[20], h[22] = 1, 1
	put32(24, board.SampleRate)
	put32(28, board.SampleRate*2)
	h[32], h[34] = 2, 16
	copy(h[36:], "data")
	put32(40, uint32(n*2))
	f.Write(h)
	out := make([]byte, n*2)
	for i := 0; i < n; i++ {
		v := s[2*i]
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		x := int16(v * 30000)
		out[2*i], out[2*i+1] = byte(x), byte(uint16(x)>>8)
	}
	f.Write(out)
}
