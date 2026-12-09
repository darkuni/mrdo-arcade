// Package stats keeps the Mr. Do!+ statistics and draws them in the side
// panels. It only watches the game (its RAM and which of its own routines
// run); it never changes how the game plays.
//
// Every score the game awards goes through one routine (032A) with DE
// pointing at the BCD award and IY at the player's block, so the routine's
// caller says exactly what happened. Where a scene ends the game stores the
// reason in the player block (IY+30h).
package stats

import (
	"encoding/json"
	"os"

	"github.com/darkuni/mrdo-arcade/internal/board"
)

// Player blocks (IY) and the offsets the tracker reads.
const (
	blockP1    = 0xe097
	blockP2    = 0xe11c
	offLives   = 0x00
	offScore   = 0x01   // 3 bytes BCD
	offScene   = 0x08   // scene - 1
	offMons    = 0x0a   // monsters still to kill this scene
	offCherry  = 0x0b   // cherries left x4
	offLetter  = 0x16   // EXTRA letters collected, bit 7 = E .. bit 3 = A
	ramFlags   = 0xe000 // bit 7: a real game, bit 6: Mr. Do in play, bit 5: 2 player game, bit 4: player 2's turn
	ramLevel   = 0xe1b6 // bit 7 set when a scene has been finished
	ramDiamond = 0xe309 // the diamond object, bit 7 while it is on the field
)

// Routine addresses and the callers of the score routine.
const (
	pcScore     = 0x032a
	pcNewPlayer = 0x0664 // clears a player block at the start of a game

	retCherry  = 0x28a8
	retCherry8 = 0x28be // 8th cherry in a row: 500 instead of 50
	retMonster = 0x3694 // monster hit by the power ball
	retAlpha   = 0x4737 // alphamonster (letter) hit by the power ball
	retBlue    = 0x4d0f // the alphamonster's blue escorts hit by the ball
	retApple   = 0x51b4 // monsters crushed by an apple
	retFood    = 0x30f2 // the bonus food in the middle
	retDiamond = 0x5496

	pcEndCherries  = 0x2890
	pcEndCherries2 = 0x3a01
	pcEndMonsters  = 0x36b3
	pcEndDiamond   = 0x54a6
	pcEndExtra     = 0x47a9
)

// Counts are one set of totals (this game, or all games) for one player.
type Counts struct {
	Games      int
	Cherries   int
	Chains     int // runs of 8 cherries (the 500 bonus)
	BallKills  int
	Monsters   int // red monsters hit by the ball
	Blues      int // blue escorts hit by the ball
	Alphas     int // alphamonsters (letters) hit by the ball
	Crushed    int // monsters squashed by apples
	BestDrop   int // most monsters under one apple
	Foods      int
	Diamonds   int
	Extras     int // EXTRA spelled out
	Deaths     int
	Scenes     int // scenes cleared
	ByCherries int // ...by eating every cherry
	ByMonsters int // ...by getting every monster
	BestScene  int
	BestScore  int
}

// Tracker follows the game.
type Tracker struct {
	GameP, LifeP [2]Counts
	Players      int
	Cur          int
	Active       bool
	Dirty        bool

	b         *board.Board
	wasInPlay bool
}

func New() *Tracker { return &Tracker{Players: 1} }

func block(p int) uint16 {
	if p == 1 {
		return blockP2
	}
	return blockP1
}

func bcd(v byte) int { return int(v>>4)*10 + int(v&15) }

// Score is player p's score as the game keeps it.
func (t *Tracker) Score(p int) int {
	a := block(p) + offScore
	return bcd(t.b.Read(a))*10000 + bcd(t.b.Read(a+1))*100 + bcd(t.b.Read(a+2))
}

// Scene is player p's scene number (1 based).
func (t *Tracker) Scene(p int) int { return int(t.b.Read(block(p)+offScene)) + 1 }

// MonstersLeft is how many monsters the current scene still has.
func (t *Tracker) MonstersLeft(p int) int { return int(t.b.Read(block(p) + offMons)) }

// CherriesLeft is how many cherries the current scene still has.
func (t *Tracker) CherriesLeft(p int) int { return (int(t.b.Read(block(p)+offCherry)) + 3) / 4 }

// Letters is the EXTRA letters collected: bit 4 = E, bit 0 = A.
func (t *Tracker) Letters(p int) int { return int(t.b.Read(block(p)+offLetter) >> 3) }

// Lives is player p's lives including the one in play.
func (t *Tracker) Lives(p int) int { return int(t.b.Read(block(p) + offLives)) }

// Attach starts watching the board.
func (t *Tracker) Attach(b *board.Board) {
	t.b = b
	b.Watch(pcScore, pcNewPlayer, pcEndCherries, pcEndCherries2, pcEndMonsters, pcEndDiamond, pcEndExtra)
	b.OnPC = t.onPC
}

func (t *Tracker) playing() bool { return t.b.Read(ramFlags)&0x80 != 0 }

func (t *Tracker) player() int {
	cpu := t.b.CPU()
	if cpu.IY == blockP2 {
		return 1
	}
	return 0
}

// gameOnly counts into this game but not the all-time records (a diamond
// the secret key made).
func (t *Tracker) gameOnly(p int, f func(c *Counts)) { f(&t.GameP[p]) }

func (t *Tracker) both(p int, f func(c *Counts)) {
	f(&t.GameP[p])
	f(&t.LifeP[p])
	t.Dirty = true
}

func (t *Tracker) onPC(pc uint16) {
	if !t.playing() {
		return
	}
	p := t.player()
	switch pc {
	case pcNewPlayer:
		t.Players = 1
		if t.b.Read(ramFlags)&0x20 != 0 {
			t.Players = 2
		}
		t.GameP[p] = Counts{}
		t.both(p, func(c *Counts) { c.Games++ })
		t.Active = true
	case pcScore:
		cpu := t.b.CPU()
		ret := uint16(t.b.Read(cpu.SP)) | uint16(t.b.Read(cpu.SP+1))<<8
		de := uint16(cpu.D)<<8 | uint16(cpu.E)
		pts := bcd(t.b.Read(de-2))*10000 + bcd(t.b.Read(de-1))*100 + bcd(t.b.Read(de))
		switch ret {
		case retCherry:
			t.both(p, func(c *Counts) { c.Cherries++ })
		case retCherry8:
			t.both(p, func(c *Counts) { c.Cherries++; c.Chains++ })
		case retMonster:
			t.both(p, func(c *Counts) { c.BallKills++; c.Monsters++ })
		case retBlue:
			t.both(p, func(c *Counts) { c.BallKills++; c.Blues++ })
		case retAlpha:
			t.both(p, func(c *Counts) { c.BallKills++; c.Alphas++ })
		case retApple:
			// the award table is 1000, 2000, 4000, 6000, 8000 for 1..5+
			n := map[int]int{1000: 1, 2000: 2, 4000: 3, 6000: 4, 8000: 5}[pts]
			if n == 0 {
				n = 1
			}
			t.both(p, func(c *Counts) {
				c.Crushed += n
				if n > c.BestDrop {
					c.BestDrop = n
				}
			})
		case retFood:
			t.both(p, func(c *Counts) { c.Foods++ })
		case retDiamond:
			if t.b.DiamondForced {
				t.gameOnly(p, func(c *Counts) { c.Diamonds++ })
			} else {
				t.both(p, func(c *Counts) { c.Diamonds++ })
			}
		}
	case pcEndCherries, pcEndCherries2:
		t.both(p, func(c *Counts) { c.Scenes++; c.ByCherries++ })
	case pcEndMonsters:
		t.both(p, func(c *Counts) { c.Scenes++; c.ByMonsters++ })
	case pcEndDiamond:
		if t.b.DiamondForced {
			t.gameOnly(p, func(c *Counts) { c.Scenes++ })
			t.b.DiamondForced = false
		} else {
			t.both(p, func(c *Counts) { c.Scenes++ })
		}
	case pcEndExtra:
		t.both(p, func(c *Counts) { c.Scenes++; c.Extras++ })
	}
}

// Frame is called once per emulated frame.
func (t *Tracker) Frame() {
	if t.b == nil {
		return
	}
	if t.b.DiamondForced && t.b.Read(ramDiamond) == 0 {
		t.b.DiamondForced = false // it timed out
	}
	fl := t.b.Read(ramFlags)
	inPlay := fl&0xc0 == 0xc0
	if t.wasInPlay && !inPlay && t.b.Read(ramLevel)&0x80 == 0 {
		// Mr. Do left play without the scene being finished: he died
		t.both(t.Cur, func(c *Counts) { c.Deaths++ })
	}
	t.wasInPlay = inPlay
	if fl&0x80 == 0 {
		t.Active = false
		return
	}
	t.Active = true
	t.Players = 1
	if fl&0x20 != 0 {
		t.Players = 2
	}
	t.Cur = int(fl>>4) & 1
	for p := 0; p < t.Players; p++ {
		sc, sn := t.Score(p), t.Scene(p)
		for _, c := range []*Counts{&t.GameP[p], &t.LifeP[p]} {
			if sc > c.BestScore {
				c.BestScore = sc
				t.Dirty = true
			}
			if sn > c.BestScene {
				c.BestScene = sn
				t.Dirty = true
			}
		}
	}
}

// Total is both players' all-time counts added up (best values: the better).
func (t *Tracker) Total() Counts {
	a, b := t.LifeP[0], t.LifeP[1]
	max := func(x, y int) int {
		if x > y {
			return x
		}
		return y
	}
	return Counts{
		Games: a.Games + b.Games, Cherries: a.Cherries + b.Cherries, Chains: a.Chains + b.Chains,
		BallKills: a.BallKills + b.BallKills, Monsters: a.Monsters + b.Monsters, Blues: a.Blues + b.Blues,
		Alphas: a.Alphas + b.Alphas, Crushed: a.Crushed + b.Crushed, BestDrop: max(a.BestDrop, b.BestDrop),
		Foods: a.Foods + b.Foods, Diamonds: a.Diamonds + b.Diamonds, Extras: a.Extras + b.Extras,
		Deaths: a.Deaths + b.Deaths, Scenes: a.Scenes + b.Scenes, ByCherries: a.ByCherries + b.ByCherries,
		ByMonsters: a.ByMonsters + b.ByMonsters, BestScene: max(a.BestScene, b.BestScene),
		BestScore: max(a.BestScore, b.BestScore),
	}
}

type saved struct{ Life [2]Counts }

// Save writes the all-time counts.
func (t *Tracker) Save(file string) error {
	d, err := json.MarshalIndent(saved{t.LifeP}, "", " ")
	if err != nil {
		return err
	}
	t.Dirty = false
	return os.WriteFile(file, d, 0o644)
}

// Load reads the all-time counts.
func (t *Tracker) Load(file string) {
	d, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var s saved
	if json.Unmarshal(d, &s) == nil {
		t.LifeP = s.Life
	}
}
