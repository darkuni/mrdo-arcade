package board

// SampleRate is the audio output rate.
const SampleRate = 44100

// snClock is the rate the SN76489s step at: 4.1 MHz / 16.
const snClock = CPUClock / 16

// syncSound runs both sound chips up to the CPU's current time, averaging
// their 256 kHz output down to SampleRate.
func (b *Board) syncSound() {
	for b.snCyc >= 16 {
		b.snCyc -= 16
		v := float64(b.sn[0].Tick()+b.sn[1].Tick()) * 0.5 / 32768
		b.snSum += v
		b.snN++
		b.snAcc += SampleRate
		if b.snAcc >= snClock {
			b.snAcc -= snClock
			s := b.snSum / float64(b.snN)
			b.snSum, b.snN = 0, 0
			// DC blocker (~10 Hz), the chips only ever output positive levels
			y := s - b.hpPrev + 0.9986*b.hp
			b.hpPrev, b.hp = s, y
			out := float32(y * 1.6 * Volume)
			b.samples = append(b.samples, out, out)
		}
	}
}

// Volume scales the output (1 = default).
var Volume = 1.0

// DrainSamples returns the stereo samples produced since the last call.
func (b *Board) DrainSamples() []float32 {
	s := b.samples
	b.samples = b.samples[len(b.samples):]
	if cap(b.samples) > 1<<16 {
		b.samples = nil
	}
	return s
}
