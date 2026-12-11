// Package cabinet is Mr. Do! as an ebiten.Game that other programs can run:
// the standalone mrdo command and the MonroeWorld's Arcade++ collection both
// use it. Update returns ebiten.Termination when the player quits (in a
// host, Esc first ends a game in progress, back to the title screen).
//
// Mr. Do! - Universal's 1982 arcade game, running natively in Go in a
// widescreen layout, with the Mr. Do!+ statistics and the PCB's DIP
// switches on screen.
//
// The game needs the original ROM set (mrdo.zip) for its program, graphics
// and colour PROMs; none of Universal's data is bundled with this program.
//
// Controls: arrows move, Z / Space / Left Ctrl power ball, 5 coin, 1 / 2
// start, L widescreen / original upright, P Mr. Do!+ panels, Tab DIP
// switches, F3 reset, F11 full screen, Esc quit.
package cabinet

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/darkuni/mrdo-arcade/internal/achieve"
	"github.com/darkuni/mrdo-arcade/internal/hiscore"
	"image"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/darkuni/mrdo-arcade/internal/assets"
	"github.com/darkuni/mrdo-arcade/internal/board"
	"github.com/darkuni/mrdo-arcade/internal/dipui"
	"github.com/darkuni/mrdo-arcade/internal/stats"
	"github.com/darkuni/mrdo-arcade/internal/video"
)

type Cabinet struct {
	b      *board.Board
	up     *image.RGBA
	hud    *image.RGBA
	land   *image.RGBA
	screen *ebiten.Image
	coin   int
	view   int // 0 widescreen, 1 original upright
	plus   bool
	pad    padTracker
	ring   *ring
	tr     *stats.Tracker
	frames int
	toast  string
	toastT int

	// 4-way joystick: the direction pressed last wins
	held  [4]bool
	order []int

	// DIP switch screen
	dip      *dipui.Screen
	hoverBtn bool
	prevNav  [5]bool
	dipMX    int
	dipMY    int

	// where the last picture went on the window, for mouse clicks
	k, ox, oy float64
	cw, ch    int
	mouseX    int
	mouseY    int
	idle      int
	player    *audio.Player
	// embedded: running inside a host program (Arcade++)
	embedded bool
	hi       *hiscore.Table // the high-score table, kept between sessions
	ach      *achieve.Engine
	run      achRun // this game's achievement progress
}

// ring is a small stereo sample FIFO between the emulation and the audio device.
type ring struct {
	mu  sync.Mutex
	buf []float32
	max int // samples kept at most (stereo pairs x 2)
}

func (r *ring) write(s []float32) {
	r.mu.Lock()
	r.buf = append(r.buf, s...)
	if over := len(r.buf) - r.max; over > 0 { // keep latency under 250 ms
		r.buf = r.buf[over&^1:]
	}
	r.mu.Unlock()
}

// Read streams the FIFO as 16-bit stereo little-endian samples.
func (r *ring) Read(out []byte) (int, error) {
	n := len(out) / 4
	r.mu.Lock()
	for i := 0; i < n; i++ {
		var lv, rv float32
		if len(r.buf) >= 2 {
			lv, rv = r.buf[0], r.buf[1]
			r.buf = r.buf[2:]
		}
		if lv > 1 {
			lv = 1
		} else if lv < -1 {
			lv = -1
		}
		if rv > 1 {
			rv = 1
		} else if rv < -1 {
			rv = -1
		}
		l, rr := int16(lv*30000), int16(rv*30000)
		out[4*i], out[4*i+1] = byte(l), byte(uint16(l)>>8)
		out[4*i+2], out[4*i+3] = byte(rr), byte(uint16(rr)>>8)
	}
	r.mu.Unlock()
	return n * 4, nil
}

func (a *Cabinet) say(s string) { a.toast, a.toastT = s, 120 }

// canvas converts a window position to canvas pixels.
func (a *Cabinet) canvas(x, y int) (int, int) {
	if a.k == 0 {
		return -1, -1
	}
	return int((float64(x) - a.ox) / a.k), int((float64(y) - a.oy) / a.k)
}

// fourWay turns the held directions into one, like the cabinet's 4-way stick.
var dirBits = [4]byte{board.JoyLeft, board.JoyRight, board.JoyUp, board.JoyDown}

func (a *Cabinet) fourWay(now [4]bool) byte {
	for i := 0; i < 4; i++ {
		if now[i] && !a.held[i] {
			a.order = append(a.order, i)
		}
		if !now[i] && a.held[i] {
			for j, d := range a.order {
				if d == i {
					a.order = append(a.order[:j], a.order[j+1:]...)
					break
				}
			}
		}
	}
	a.held = now
	if len(a.order) == 0 {
		return 0
	}
	return dirBits[a.order[len(a.order)-1]]
}

func (a *Cabinet) updateDips(pd padState) {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyTab) || pd.dips || pd.b {
		a.dip.Open = false
		return
	}
	// mouse: the item under the pointer is highlighted, a click changes it
	cx, cy := ebiten.CursorPosition()
	mx, my := a.canvas(cx, cy)
	if cx != a.dipMX || cy != a.dipMY {
		a.dipMX, a.dipMY = cx, cy
		a.dip.Hover(mx, my)
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		a.dip.ClickAt(mx, my)
	}
	for _, id := range inpututil.AppendJustPressedTouchIDs(nil) {
		a.dip.ClickAt(a.canvas(ebiten.TouchPosition(id)))
	}
	// keyboard / gamepad: move the highlight, change the highlighted item
	k := inpututil.IsKeyJustPressed
	nav := [5]bool{pd.left, pd.right, pd.up, pd.down, pd.a}
	edge := func(i int) bool { return nav[i] && !a.prevNav[i] }
	switch {
	case k(ebiten.KeyLeft) || k(ebiten.KeyUp) || edge(0) || edge(2):
		a.dip.Move(-1)
	case k(ebiten.KeyRight) || k(ebiten.KeyDown) || edge(1) || edge(3):
		a.dip.Move(1)
	}
	if k(ebiten.KeyEnter) || k(ebiten.KeySpace) || edge(4) {
		a.dip.Activate()
	}
	a.prevNav = nav
}

func (a *Cabinet) Update() error {
	pd := a.pad.poll()
	if pd.quit {
		return a.quit()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	// the secret: Ctrl + Alt + Shift + D arms a diamond under the next
	// apple that breaks
	if inpututil.IsKeyJustPressed(ebiten.KeyD) && ebiten.IsKeyPressed(ebiten.KeyControl) &&
		ebiten.IsKeyPressed(ebiten.KeyAlt) && ebiten.IsKeyPressed(ebiten.KeyShift) {
		a.b.ForceDiamond = !a.b.ForceDiamond
		if a.b.ForceDiamond {
			a.say("THE NEXT APPLE HIDES A DIAMOND")
		} else {
			a.say("DIAMOND DISARMED")
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF3) || pd.reset {
		a.dip.Reset()
	}
	// show the mouse pointer only while it is being used
	cx, cy := ebiten.CursorPosition()
	if cx != a.mouseX || cy != a.mouseY || a.dip.Open || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		a.idle = 0
	} else {
		a.idle++
	}
	a.mouseX, a.mouseY = cx, cy
	if a.idle > 120 {
		ebiten.SetCursorMode(ebiten.CursorModeHidden)
	} else {
		ebiten.SetCursorMode(ebiten.CursorModeVisible)
	}

	joy := byte(0xff)
	sys := byte(0xff)  // P1 port: starts, tilt
	coin := byte(0xff) // P2 port: coins (and the cocktail controls)
	if a.dip.Open {
		a.updateDips(pd)
	} else {
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			return a.quit()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyTab) || pd.dips {
			a.dip.Open, a.dip.Focus = true, -1
			if pd.dips {
				a.dip.Focus = 0
			}
			a.prevNav = [5]bool{pd.left, pd.right, pd.up, pd.down, pd.a}
		}
		a.hoverBtn = false
		if a.view == 0 {
			mx, my := a.canvas(cx, cy)
			on := dipui.In(DipButton, mx, my) && !a.tr.Active
			a.hoverBtn = on && a.idle < 120
			// a click on the button always counts, moving or not
			if on && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
				a.dip.Open, a.dip.Focus = true, -1
			}
			for _, id := range inpututil.AppendJustPressedTouchIDs(nil) {
				if tx, ty := a.canvas(ebiten.TouchPosition(id)); dipui.In(DipButton, tx, ty) && !a.tr.Active {
					a.dip.Open, a.dip.Focus = true, -1
				}
			}
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyL) || pd.view {
			a.view = (a.view + 1) % 2
			a.saveSettings()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyP) || pd.plus {
			a.plus = !a.plus
			if a.plus {
				a.say("MR. DO!+ ON")
			} else {
				a.say("MR. DO!+ OFF")
			}
			a.saveSettings()
		}
		down := ebiten.IsKeyPressed
		joy &^= a.fourWay([4]bool{
			down(ebiten.KeyLeft) || pd.left, down(ebiten.KeyRight) || pd.right,
			down(ebiten.KeyUp) || pd.up, down(ebiten.KeyDown) || pd.down,
		})
		if down(ebiten.KeyZ) || down(ebiten.KeySpace) || down(ebiten.KeyControlLeft) || pd.fire {
			joy &^= board.JoyFire
		}
		if down(ebiten.Key1) || pd.start1 {
			sys &^= board.Start1
		}
		if down(ebiten.Key2) || pd.start2 {
			sys &^= board.Start2
		}
		if inpututil.IsKeyJustPressed(ebiten.Key5) || pd.coin {
			a.coin = 4
		}
		if a.coin > 0 {
			coin &^= board.Coin1
			a.coin--
		}
		if down(ebiten.Key6) {
			coin &^= board.Coin2
		}
	}
	// upright cabinet: both players share the one set of controls; the
	// second port's stick bits are only read in a cocktail cabinet
	a.b.P1 = sys&0xe0 | joy&0x1f
	a.b.P2 = coin&0xe0 | joy&0x1f

	a.b.RunFrame()
	a.ring.write(a.b.DrainSamples())
	a.tr.Frame()
	a.updateAchievements()
	a.hi.Frame()
	a.frames++
	if a.toastT > 0 {
		a.toastT--
	}
	if a.frames%600 == 0 {
		a.saveStats()
	}
	return nil
}

func (a *Cabinet) Draw(screen *ebiten.Image) {
	pal := a.b.Palette()
	var img *image.RGBA
	switch {
	case a.dip.Open:
		a.dip.Frames = a.frames
		a.dip.Draw(a.land)
		img = a.land
	case a.view == 0:
		video.Upright(a.up, a.b.Frame[:], pal)
		video.Upright(a.hud, a.b.Tiles[:], pal)
		video.Landscape(a.land, a.up, a.hud)
		if a.plus {
			stats.DrawPanels(a.land, a.tr)
		}
		a.dip.DrawButton(a.land, DipButton, a.hoverBtn, a.tr.Active)
		a.drawAchievements(a.land, video.SideW)
		img = a.land
	default:
		video.Upright(a.up, a.b.Frame[:], pal)
		a.drawAchievements(a.up, 0)
		img = a.up
	}
	if a.toastT > 0 {
		stats.DrawToast(img, a.toast)
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if a.screen == nil || a.screen.Bounds().Dx() != w || a.screen.Bounds().Dy() != h {
		a.screen = ebiten.NewImage(w, h)
	}
	a.screen.WritePixels(img.Pix)
	sw, sh := screen.Bounds().Dx(), screen.Bounds().Dy()
	k := float64(sw) / float64(w)
	if ky := float64(sh) / float64(h); ky < k {
		k = ky
	}
	if k >= 1 {
		k = float64(int(k))
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(k, k)
	a.ox, a.oy = (float64(sw)-k*float64(w))/2, (float64(sh)-k*float64(h))/2
	a.k, a.cw, a.ch = k, w, h
	op.GeoM.Translate(a.ox, a.oy)
	screen.DrawImage(a.screen, op)
}

func (a *Cabinet) Layout(outW, outH int) (int, int) {
	// work in device pixels so the picture can be scaled by whole numbers
	s := ebiten.Monitor().DeviceScaleFactor()
	return int(float64(outW) * s), int(float64(outH) * s)
}

// DipButton is where the DIP SWITCHES button sits in the left bar.
var DipButton = dipui.Rect{X: 3, Y: video.LandH - 19, W: video.SideW - 7, H: 16}

// ---- settings ----------------------------------------------------------------

type settings struct {
	View int
	Plus bool
	DSW1 *int
	DSW2 *int
}

func configFile(name string) string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "mrdo", name)
}

func (a *Cabinet) saveSettings() {
	f := configFile("settings.json")
	if f == "" {
		return
	}
	d1, d2 := int(a.b.DSW1), int(a.b.DSW2)
	d, _ := json.MarshalIndent(settings{View: a.view, Plus: a.plus, DSW1: &d1, DSW2: &d2}, "", " ")
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	_ = os.WriteFile(f, d, 0o644)
}

func loadSettings() settings {
	s := settings{View: 0, Plus: true}
	if f := configFile("settings.json"); f != "" {
		if d, err := os.ReadFile(f); err == nil {
			_ = json.Unmarshal(d, &s)
		}
	}
	if s.View < 0 || s.View > 1 {
		s.View = 0
	}
	return s
}

func (a *Cabinet) saveStats() {
	if f := configFile("stats.json"); f != "" && a.tr.Dirty {
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		_ = a.tr.Save(f)
	}
}

// ---- ROM lookup ------------------------------------------------------------------

func searchDirs() []string {
	dirs := []string{"."}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		dirs = append(dirs, d, filepath.Join(d, "roms"), filepath.Join(d, "..", "Resources"), filepath.Join(d, "..", "..", ".."))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, home)
	}
	return dirs
}

// FindROMs returns the ROM sets it can find: mrdo.zip or mrdobl.zip next to
// the program, in a "roms" folder there, the working directory or home.
func FindROMs() []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range searchDirs() {
		for _, n := range []string{"mrdo.zip", "mrdobl.zip"} {
			c, _ := filepath.Abs(filepath.Join(d, n))
			if seen[c] {
				continue
			}
			if _, err := os.Stat(c); err == nil {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// romProblem explains a ROM loading failure, for the error New returns.
func romProblem(err error, paths []string) string {
	var me *assets.MissingError
	switch {
	case len(paths) == 0:
		return "ROM set not found.\n\nPut mrdo.zip next to\nmrdo.exe, or drag the zip\nonto the exe."
	case errors.As(err, &me):
		m := "Found:\n"
		for _, p := range paths {
			m += "  " + filepath.Base(p) + "\n"
		}
		m += "\nbut these files are missing:\n"
		for i, n := range me.Missing {
			m += " " + n
			if i%3 == 2 {
				m += "\n"
			}
		}
		return m
	}
	return fmt.Sprintf("Could not load the ROMs:\n%v", err)
}

// Name is the game's title; ROMZips the MAME sets it can use.
const Name = "Mr. Do!"

var ROMZips = []string{"mrdo.zip", "mrdobl.zip"}

// Options for New.
type Options struct {
	// ROMPaths are the ROM zips; empty searches the usual places (FindROMs).
	ROMPaths []string
	// Classic: the plain original, upright and no read-outs. Plus forces the
	// widescreen Mr. Do!+ view. Neither: the remembered view.
	Classic, Plus bool
	// Audio is the host's audio context. Nil makes one at board.SampleRate.
	Audio *audio.Context
	// Embedded means a host owns the window.
	Embedded bool
}

// New loads the ROMs, boots the machine and starts its sound. A ROM problem
// comes back as an error whose text explains it.
func New(opt Options) (*Cabinet, error) {
	paths := opt.ROMPaths
	if len(paths) == 0 {
		paths = FindROMs()
	}
	roms, err := assets.Load(paths...)
	if err != nil {
		return nil, errors.New(romProblem(err, paths))
	}
	ctx := opt.Audio
	if ctx == nil {
		ctx = audio.NewContext(board.SampleRate)
	}
	b := board.New(roms)
	b.Rate = int64(ctx.SampleRate())
	st := loadSettings()
	if opt.Classic {
		st.View, st.Plus = 1, false // the plain original: upright, no read-outs
	} else if opt.Plus {
		st.View, st.Plus = 0, true
	}
	if st.DSW1 != nil {
		b.DSW1 = byte(*st.DSW1)
	}
	if st.DSW2 != nil {
		b.DSW2 = byte(*st.DSW2)
	}
	a := &Cabinet{
		embedded: opt.Embedded,
		b:        b,
		up:       image.NewRGBA(image.Rect(0, 0, video.ScreenW, video.ScreenH)),
		hud:      image.NewRGBA(image.Rect(0, 0, video.ScreenW, video.ScreenH)),
		land:     image.NewRGBA(image.Rect(0, 0, video.LandW, video.LandH)),
		ring:     &ring{max: ctx.SampleRate() / 2},
		view:     st.View,
		plus:     st.Plus,
		tr:       stats.New(),
	}
	a.dip = dipui.New(board.DIPSpec, func(i int) byte {
		if i == 0 {
			return b.DSW1
		}
		return b.DSW2
	}, func(i int, v byte) {
		if i == 0 {
			b.DSW1 = v
		} else {
			b.DSW2 = v
		}
	})
	a.dip.OnReset, a.dip.Changed, a.dip.Say = b.Reset, a.saveSettings, a.say
	if f := configFile("stats.json"); f != "" {
		a.tr.Load(f)
	}
	a.tr.Attach(b)
	a.ach = achieve.New(achievementGame, achievementList, ctx)
	{
		mem := a.b.RAM[:] // MAME hiscore.dat's mrdo entry
		a.hi = hiscore.New("mrdo",
			hiscore.Region{Mem: mem, Off: 0x017, Len: 0x64, Start: 0x01, End: 0x00})
	}
	a.player, err = ctx.NewPlayer(a.ring)
	if err != nil {
		return nil, err
	}
	a.player.SetBufferSize(70 * time.Millisecond)
	a.player.Play()
	return a, nil
}

// WindowSize is the window size the standalone program opens with.
func WindowSize() (int, int) { return video.LandW * 3, video.LandH * 3 }

// Close stops the sound and saves statistics and settings.
func (a *Cabinet) Close() {
	if a.player != nil {
		a.player.Pause()
		_ = a.player.Close()
		a.player = nil
	}
	a.saveStats()
	a.saveSettings()
}

// quit is Esc or the Select+Start hold. Standalone it closes the program. In
// a host it first ends a game in progress with a PCB reset, which brings the
// title screen back; from the title screen it hands control back to the host.
func (a *Cabinet) quit() error {
	if a.embedded && a.tr.Active {
		a.b.Reset()
		a.tr.Active = false
		return nil
	}
	return ebiten.Termination
}
