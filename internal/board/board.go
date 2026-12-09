// Package board is the Mr. Do! PCB (Universal 8201): a Z80 at 4.1 MHz, two
// SN76489 sound chips, two 32x32 character layers and 64 16x16 sprites.
// Memory map, video and palette follow MAME's mrdo driver.
package board

import (
	"image/color"

	"github.com/darkuni/mrdo-arcade/internal/assets"
	"github.com/darkuni/mrdo-arcade/internal/sn76489"
	"github.com/darkuni/mrdo-arcade/internal/z80"
)

// Input bits (active low) for P1 (a000) and P2 (a001).
const (
	JoyLeft  = 0x01
	JoyDown  = 0x02
	JoyRight = 0x04
	JoyUp    = 0x08
	JoyFire  = 0x10
	Start1   = 0x20 // P1 port
	Start2   = 0x40 // P1 port
	Tilt     = 0x80 // P1 port
	Coin1    = 0x40 // P2 port
	Coin2    = 0x80 // P2 port
)

// Timing: 8.2 MHz / 2 for the CPU, 19.6 MHz / 4 pixel clock, 312 x 262.
const (
	CPUClock     = 4100000
	LinesPerFrm  = 262
	VBlankLine   = 224                // first line after the visible area (lines 32..223)
	cyclesPerLnN = CPUClock * 312 * 4 // numerator: cycles per line = CPUClock * 312 / 4.9 MHz
	cyclesPerLnD = 19600000
)

// Board is the whole machine.
type Board struct {
	cpu  *z80.CPU
	roms *assets.ROMs
	bus  bus

	BGRAM            [0x800]byte  // 8000-87ff
	FGRAM            [0x800]byte  // 8800-8fff
	SprRAM           [0x100]byte  // 9000-90ff
	RAM              [0x1000]byte // e000-efff
	Flip             bool
	ScrollX, ScrollY byte

	// Inputs, active low. DSW1 / DSW2 are the two DIP switch banks.
	P1, P2     byte
	DSW1, DSW2 byte

	irq    bool
	cycAcc int64 // fractional cycle accounting, in 1/cyclesPerLnD units
	sn     [2]*sn76489.Chip
	snCyc  int
	snAcc  int64
	// Rate is the audio output rate; 0 means SampleRate.
	Rate    int64
	snSum   float64
	snN     int
	hp      float64 // DC blocker state
	hpPrev  float64
	samples []float32

	pal     [256]color.RGBA
	sprLUT  [64]byte
	fgTiles [512][64]byte
	bgTiles [512][64]byte
	sprites [128][256]byte

	// Frame is the last rendered picture in colour indices (0..255),
	// 256x256 in the board's own (unrotated) orientation. Tiles is the same
	// without sprites.
	Frame [256 * 256]byte
	Tiles [256 * 256]byte

	// Frames counts emulated frames since power on.
	Frames uint64
	// OnWrite, if set, sees every CPU write to work RAM (e000-efff).
	OnWrite func(addr uint16, v byte)
	// OnPC is called before the CPU executes an instruction at an address
	// registered with Watch. It must only look, never change anything.
	OnPC  func(pc uint16)
	watch [0x10000]bool

	// ForceDiamond (the secret key) makes the next apple that breaks leave
	// a diamond: the game's own spawn check at 50C9 rolls its random number
	// and only spawns one when the top bits are zero (1 in 512, or 1 in
	// 2048 with the Special DIP on Hard); this hands it a zero roll once.
	// DiamondForced stays set while that diamond is on the field.
	ForceDiamond  bool
	DiamondForced bool
}

// pcDiamondRoll is right after the spawn check's random number call.
const pcDiamondRoll = 0x50d6

// Watch registers addresses for OnPC.
func (b *Board) Watch(addrs ...uint16) {
	for _, a := range addrs {
		b.watch[a] = true
	}
}

type bus struct{ b *Board }

// New builds the board from the ROMs and powers it on.
func New(r *assets.ROMs) *Board {
	b := &Board{roms: r, P1: 0xff, P2: 0xff, DSW1: DefaultDSW1, DSW2: DefaultDSW2}
	b.bus.b = b
	b.cpu = &z80.CPU{Bus: &b.bus}
	b.sn[0], b.sn[1] = sn76489.New(), sn76489.New()
	b.decode()
	b.watch[pcDiamondRoll] = true
	b.Reset()
	return b
}

// Reset is the cabinet's power cycle: the CPU restarts and work RAM keeps
// whatever it had (the game clears it itself), like pressing the PCB reset.
func (b *Board) Reset() {
	b.cpu.Reset()
	b.cpu.Bus = &b.bus
	b.sn[0].Reset()
	b.sn[1].Reset()
	b.irq = false
	b.Flip = false
	b.ScrollX, b.ScrollY = 0, 0
}

// PowerOn clears every RAM as well, like switching the cabinet off and on.
func (b *Board) PowerOn() {
	b.BGRAM = [0x800]byte{}
	b.FGRAM = [0x800]byte{}
	b.SprRAM = [0x100]byte{}
	b.RAM = [0x1000]byte{}
	b.Reset()
}

// Read is a debug read of the CPU's address space (no side effects).
func (b *Board) Read(a uint16) byte { return b.bus.Read(a) }

func (m *bus) Read(a uint16) byte {
	b := m.b
	switch {
	case a < 0x8000:
		return b.roms.Main[a]
	case a < 0x8800:
		return b.BGRAM[a-0x8000]
	case a < 0x9000:
		return b.FGRAM[a-0x8800]
	case a == 0x9803:
		// protection PAL: MAME returns the ROM byte HL points at
		hl := uint16(b.cpu.H)<<8 | uint16(b.cpu.L)
		if hl < 0x8000 {
			return b.roms.Main[hl]
		}
		return 0
	case a == 0xa000:
		return b.P1
	case a == 0xa001:
		return b.P2
	case a == 0xa002:
		return b.DSW1
	case a == 0xa003:
		return b.DSW2
	case a >= 0xe000 && a < 0xf000:
		return b.RAM[a-0xe000]
	}
	return 0
}

func (m *bus) Write(a uint16, v byte) {
	b := m.b
	switch {
	case a < 0x8000:
	case a < 0x8800:
		b.BGRAM[a-0x8000] = v
	case a < 0x9000:
		b.FGRAM[a-0x8800] = v
	case a < 0x9100:
		b.SprRAM[a-0x9000] = v
	case a == 0x9800:
		b.Flip = v&1 != 0
	case a == 0x9801:
		b.syncSound()
		b.sn[0].Write(v)
	case a == 0x9802:
		b.syncSound()
		b.sn[1].Write(v)
	case a >= 0xe000 && a < 0xf000:
		b.RAM[a-0xe000] = v
		if b.OnWrite != nil {
			b.OnWrite(a, v)
		}
	case a >= 0xf000 && a < 0xf800:
		b.ScrollX = v
	case a >= 0xf800:
		if b.Flip {
			b.ScrollY = byte(256 - int(v))
		} else {
			b.ScrollY = v
		}
	}
}

func (m *bus) In(p uint16) byte     { return 0xff }
func (m *bus) Out(p uint16, v byte) {}

// RunFrame emulates one video frame (262 lines) and renders the picture.
func (b *Board) RunFrame() {
	for line := 0; line < LinesPerFrm; line++ {
		if line == VBlankLine {
			b.render()
			b.irq = true // irq0_line_hold: held until the CPU takes it
		}
		b.cycAcc += cyclesPerLnN
		for b.cycAcc >= cyclesPerLnD {
			if b.irq && b.cpu.IRQ(0xff) {
				b.irq = false
			}
			if b.watch[b.cpu.PC] && !b.cpu.Halted {
				if b.cpu.PC == pcDiamondRoll && b.ForceDiamond {
					b.cpu.H, b.cpu.L = 0, 0
					b.ForceDiamond, b.DiamondForced = false, true
				}
				if b.OnPC != nil {
					b.OnPC(b.cpu.PC)
				}
			}
			n := b.cpu.Step()
			b.snCyc += n
			b.cycAcc -= int64(n) * cyclesPerLnD
		}
	}
	b.syncSound()
	b.Frames++
}

// PC is the CPU's program counter (for tools).
func (b *Board) PC() uint16 { return b.cpu.PC }

// CPU exposes the Z80 (for development tools and the stats tracker).
func (b *Board) CPU() *z80.CPU { return b.cpu }
