package board

// DIP switch banks, as MAME documents them (mrdo driver). "Special" is the
// diamond chance: the spawn check at 50C9 tests it (see board.ForceDiamond). Bits are active
// low: a switch that is ON pulls its bit to 0.
const (
	DefaultDSW1 = 0xdf // easy, rack test off, special easy, extra easy, upright, 3 lives
	DefaultDSW2 = 0xff // 1 coin 1 credit on both chutes
)

// Setting is one named value of a DIP field.
type Setting struct {
	Value byte
	Name  string
}

// Field is a group of DIP switch bits with a meaning.
type Field struct {
	Bank     int // 0 = SW1 (DSW1), 1 = SW2 (DSW2)
	Mask     byte
	Name     string
	Settings []Setting
}

var coinage = []Setting{
	{0x6, "4 COIN 1 CREDIT"}, {0x8, "3 COIN 1 CREDIT"}, {0xa, "2 COIN 1 CREDIT"}, {0x7, "3 COIN 2 CREDIT"},
	{0xf, "1 COIN 1 CREDIT"}, {0x9, "2 COIN 3 CREDIT"}, {0xe, "1 COIN 2 CREDIT"}, {0xd, "1 COIN 3 CREDIT"},
	{0xc, "1 COIN 4 CREDIT"}, {0xb, "1 COIN 5 CREDIT"}, {0x0, "FREE PLAY"},
}

func shifted(s []Setting, sh uint) []Setting {
	out := make([]Setting, len(s))
	for i, v := range s {
		out[i] = Setting{v.Value << sh, v.Name}
	}
	return out
}

// Fields lists every DIP field of the two banks.
var Fields = []Field{
	{0, 0x03, "DIFFICULTY", []Setting{{0x03, "EASY"}, {0x02, "MEDIUM"}, {0x01, "HARD"}, {0x00, "HARDEST"}}},
	{0, 0x04, "RACK TEST", []Setting{{0x04, "OFF"}, {0x00, "ON (CHEAT)"}}},
	{0, 0x08, "SPECIAL", []Setting{{0x08, "EASY - DIAMOND 1 IN 512"}, {0x00, "HARD - DIAMOND 1 IN 2048"}}},
	{0, 0x10, "EXTRA", []Setting{{0x10, "EASY"}, {0x00, "HARD"}}},
	{0, 0x20, "CABINET", []Setting{{0x00, "UPRIGHT"}, {0x20, "COCKTAIL"}}},
	{0, 0xc0, "LIVES", []Setting{{0x00, "2"}, {0xc0, "3"}, {0x80, "4"}, {0x40, "5"}}},
	{1, 0xf0, "COIN A", shifted(coinage, 4)},
	{1, 0x0f, "COIN B", coinage},
}

// SwitchNumber is the number printed on the PCB for bit n of a bank
// (MAME's DIPLOCATION: bit 0 is switch 8, bit 7 is switch 1).
func SwitchNumber(bit int) int { return 8 - bit }

// Describe returns the setting name of field f for the bank value v.
func (f Field) Describe(v byte) string {
	for _, s := range f.Settings {
		if v&f.Mask == s.Value {
			return s.Name
		}
	}
	if f.Bank == 1 {
		return "1 COIN 1 CREDIT" // the unlisted coinage codes all give 1/1
	}
	return "?"
}
