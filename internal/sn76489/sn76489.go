// Package sn76489 is the Texas Instruments SN76489 sound chip (three square
// wave tones and a noise channel), following MAME's sn76496.cpp for the
// SN76489 variant: 15-bit noise shift register (feedback 0x4000, taps bits
// 0 and 1), clock divided by 16, 2 dB volume steps.
package sn76489

// Chip is one SN76489. Tick advances it by one divided clock (clock / 16).
type Chip struct {
	reg     [8]uint16
	last    int
	period  [4]int32
	count   [4]int32
	output  [4]uint8
	volume  [4]int32
	rng     uint32
	divider int
}

const (
	feedback = 0x4000
	tap1     = 0x01
	tap2     = 0x02
)

var volTable [16]int32

func init() {
	out := float64(0x7fff / 4)
	for i := 0; i < 15; i++ {
		volTable[i] = int32(out)
		out /= 1.258925412 // 2 dB
	}
	volTable[15] = 0
}

// New returns a chip in its power-on state.
func New() *Chip {
	c := &Chip{}
	c.Reset()
	return c
}

// Reset puts the chip in its power-on state.
func (c *Chip) Reset() {
	*c = Chip{}
	for i := 0; i < 4; i++ {
		c.period[i] = 0x400
		c.volume[i] = volTable[0]
	}
	c.period[3] = 0
	c.rng = feedback
	c.output[3] = uint8(c.rng & 1)
}

// Write is a byte written to the chip's data port.
func (c *Chip) Write(data byte) {
	var r int
	if data&0x80 != 0 {
		r = int(data&0x70) >> 4
		c.last = r
		c.reg[r] = c.reg[r]&0x3f0 | uint16(data&0x0f)
	} else {
		r = c.last
	}
	ch := r >> 1
	switch r {
	case 0, 2, 4:
		if data&0x80 == 0 {
			c.reg[r] = c.reg[r]&0x0f | uint16(data&0x3f)<<4
		}
		if c.reg[r] != 0 {
			c.period[ch] = int32(c.reg[r])
		} else {
			c.period[ch] = 0x400
		}
		if r == 4 && c.reg[6]&3 == 3 {
			c.period[3] = c.period[2] << 1
		}
	case 1, 3, 5, 7:
		c.volume[ch] = volTable[data&0x0f]
		if data&0x80 == 0 {
			c.reg[r] = c.reg[r]&0x3f0 | uint16(data&0x0f)
		}
	case 6:
		if data&0x80 == 0 {
			c.reg[r] = c.reg[r]&0x3f0 | uint16(data&0x0f)
		}
		n := c.reg[6]
		if n&3 == 3 {
			c.period[3] = c.period[2] << 1
		} else {
			c.period[3] = 1 << (5 + n&3)
		}
		c.rng = feedback
		c.output[3] = uint8(c.rng & 1)
	}
}

// Tick advances the chip by one divided clock (input clock / 16) and
// returns its output, 0 .. 32764.
func (c *Chip) Tick() int32 {
	for i := 0; i < 3; i++ {
		c.count[i]--
		if c.count[i] <= 0 {
			c.output[i] ^= 1
			c.count[i] = c.period[i]
		}
	}
	c.count[3]--
	if c.count[3] <= 0 {
		a := c.rng&tap1 != 0
		b := c.rng&tap2 != 0 && c.reg[6]&4 != 0
		c.rng >>= 1
		if a != b {
			c.rng |= feedback
		}
		c.output[3] = uint8(c.rng & 1)
		c.count[3] = c.period[3]
	}
	var out int32
	for i := 0; i < 4; i++ {
		if c.output[i] != 0 {
			out += c.volume[i]
		}
	}
	return out
}
