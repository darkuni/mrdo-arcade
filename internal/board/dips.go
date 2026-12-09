package board

import "github.com/darkuni/mrdo-arcade/internal/dipui"

// DIP switch banks, as MAME documents them (mrdo driver). "Special" is the
// diamond chance: the spawn check at 50C9 tests it (see board.ForceDiamond).
// Bits are active low: a switch that is ON pulls its bit to 0.
const (
	DefaultDSW1 = 0xdf // easy, rack test off, special easy, extra easy, upright, 3 lives
	DefaultDSW2 = 0xff // 1 coin 1 credit on both chutes
)

var coinage = []dipui.Setting{
	{Value: 0x6, Name: "4 COINS 1 CREDIT"}, {Value: 0x8, Name: "3 COINS 1 CREDIT"}, {Value: 0xa, Name: "2 COINS 1 CREDIT"},
	{Value: 0x7, Name: "3 COINS 2 CREDITS"}, {Value: 0xf, Name: "1 COIN 1 CREDIT"}, {Value: 0x9, Name: "2 COINS 3 CREDITS"},
	{Value: 0xe, Name: "1 COIN 2 CREDITS"}, {Value: 0xd, Name: "1 COIN 3 CREDITS"}, {Value: 0xc, Name: "1 COIN 4 CREDITS"},
	{Value: 0xb, Name: "1 COIN 5 CREDITS"}, {Value: 0x0, Name: "FREE PLAY"},
}

func shifted(s []dipui.Setting, sh uint) []dipui.Setting {
	out := make([]dipui.Setting, len(s))
	for i, v := range s {
		out[i] = dipui.Setting{Value: v.Value << sh, Name: v.Name, Warn: v.Warn}
	}
	return out
}

// DIPSpec is Mr. Do!'s two switch banks for the DIP screen. Both banks are
// numbered with bit 0 as switch 8 (MAME's DIPLOCATION).
var DIPSpec = &dipui.Spec{
	Title: "MR. DO! DIP SWITCHES",
	Banks: []dipui.Bank{
		{Name: "SW1", Port: "DSW1", Default: DefaultDSW1, Switch: dipui.Reversed},
		{Name: "SW2", Port: "DSW2", Default: DefaultDSW2, Switch: dipui.Reversed},
	},
	Fields: []dipui.Field{
		{Bank: 0, Mask: 0x03, Name: "DIFFICULTY", Settings: []dipui.Setting{{Value: 0x03, Name: "EASY"}, {Value: 0x02, Name: "MEDIUM"}, {Value: 0x01, Name: "HARD"}, {Value: 0x00, Name: "HARDEST"}}},
		{Bank: 0, Mask: 0x04, Name: "RACK TEST", Settings: []dipui.Setting{{Value: 0x04, Name: "OFF"}, {Value: 0x00, Name: "ON (CHEAT)", Warn: true}}},
		{Bank: 0, Mask: 0x08, Name: "SPECIAL", Settings: []dipui.Setting{{Value: 0x08, Name: "EASY - DIAMOND 1 IN 512"}, {Value: 0x00, Name: "HARD - DIAMOND 1 IN 2048"}}},
		{Bank: 0, Mask: 0x10, Name: "EXTRA", Settings: []dipui.Setting{{Value: 0x10, Name: "EASY"}, {Value: 0x00, Name: "HARD"}}},
		{Bank: 0, Mask: 0x20, Name: "CABINET", Settings: []dipui.Setting{{Value: 0x00, Name: "UPRIGHT"}, {Value: 0x20, Name: "COCKTAIL"}}},
		{Bank: 0, Mask: 0xc0, Name: "LIVES", Settings: []dipui.Setting{{Value: 0x00, Name: "2"}, {Value: 0xc0, Name: "3"}, {Value: 0x80, Name: "4"}, {Value: 0x40, Name: "5"}}},
		{Bank: 1, Mask: 0xf0, Name: "COIN A", Settings: shifted(coinage, 4), Other: "1 COIN 1 CREDIT"},
		{Bank: 1, Mask: 0x0f, Name: "COIN B", Settings: coinage, Other: "1 COIN 1 CREDIT"},
	},
	Notes: []string{
		"SETTINGS FROM MAME'S MRDO DRIVER. SAVED WITH YOUR SETTINGS.",
		"F3 OR RIGHT STICK CLICK RESETS ANY TIME.",
	},
}
