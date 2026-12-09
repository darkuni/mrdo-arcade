package cabinet

import (
	"github.com/darkuni/mrdo-arcade/internal/achieve"
	"github.com/darkuni/mrdo-arcade/internal/board"
	"github.com/darkuni/mrdo-arcade/internal/stats"
)

// Mr. Do!'s achievements are the RetroAchievements arcade set (22
// achievements, 315 points, by KloggMonkey), which plays on the 3-lives
// setting: the same titles, descriptions, points and order. The counts come
// from the Mr. Do!+ tracker, which follows the game's own scoring calls.
const achievementGame = "mrdo"

var achievementList = []achieve.Def{
	{ID: 1, Title: "Beginner Do!", Desc: "Complete scene 3", Points: 5, Kind: "progression"},
	{ID: 2, Title: "Advanced Do!", Desc: "Complete scene 6", Points: 10, Kind: "progression"},
	{ID: 3, Title: "Pro Do!", Desc: "Complete scene 9", Points: 25, Kind: "progression"},
	{ID: 4, Title: "Master Do!", Desc: "Complete scene 10", Points: 50, Kind: "win"},
	{ID: 5, Title: "Points!", Desc: "Score 50,000", Points: 10},
	{ID: 6, Title: "More Points!", Desc: "Score 100,000", Points: 25},
	{ID: 7, Title: "Super Ball Held", Desc: "Complete a scene without using the super ball", Points: 5},
	{ID: 8, Title: "Do the Do!", Desc: "Earn an extra Mr. Do", Points: 10},
	{ID: 9, Title: "Double Do!", Desc: "Earn 2 extra Mr. Do before game over", Points: 25},
	{ID: 10, Title: "Apple Drop Quadruple", Desc: "Eliminate 4 enemies with an apple for 6,000", Points: 5},
	{ID: 11, Title: "Apple Drop Max", Desc: "Eliminate 5+ enemies with an apple for 8,000", Points: 5},
	{ID: 12, Title: "Cherry 500", Desc: "Collect the cherry chain 500 point bonus 5 times in a scene", Points: 10},
	{ID: 13, Title: "Special!", Desc: "Collect a diamond", Points: 10},
	{ID: 14, Title: "Triple Apple Muncher", Desc: "Eliminate all 3 munchers using apples in a single muncher attack", Points: 10},
	{ID: 15, Title: "Cherry-O", Desc: "Complete 5 scenes by collecting all cherries before game over", Points: 10},
	{ID: 16, Title: "Dino-Might", Desc: "Complete 5 scenes by eliminating all mini-dinos before game over", Points: 10},
	{ID: 17, Title: "Apple Jacked", Desc: "Eliminate all mini-dinos of a scene with a single apple", Points: 10},
	{ID: 18, Title: "Mr. Pacifist", Desc: "Complete a scene without eliminating any enemies", Points: 10},
	{ID: 19, Title: "Mr. Consistency", Desc: "Score at least 10k in 3 consecutive scenes", Points: 10},
	{ID: 20, Title: "Mr. Big Points", Desc: "Score at least 15k in a scene", Points: 10},
	{ID: 21, Title: "Isaac Newton", Desc: "Cause 25 apples to fall on enemies before game over", Points: 25},
	{ID: 22, Title: "Foodie", Desc: "Collect the bonus food 10 times before game over", Points: 25},
}

// RAM (0xe000), at the set's code-note addresses.
const (
	mdBall     = 0xeb64 // 0xcd when the power ball is thrown
	mdMuncher1 = 0xe2d9 // 0x40 and up: crushed by an apple
	mdMuncher2 = 0xe2e8
	mdMuncher3 = 0xe2f7
)

type achRun struct {
	started bool
	last    stats.Counts // the counts last frame
	scene   stats.Counts // ...when the scene began
	score0  int          // score when the scene began
	dinos0  int          // monsters the scene began with
	wait    int          // frames until the new scene's monsters are read
	ball    bool         // the ball was thrown this scene
	drops   int          // apples that fell on enemies, this game
	scores  []int        // each finished scene's score
}

// stockDIPs: difficulty, rack test, special, extra and lives at the factory
// setting (the cabinet type and coinage don't change the game).
func (a *Cabinet) stockDIPs() (bool, string) {
	if a.b.DSW1&0xdf != board.DefaultDSW1&0xdf {
		return false, "ACHIEVEMENTS NEED FACTORY DIP SWITCHES"
	}
	return true, ""
}

func (a *Cabinet) checkAchievements() {
	if a.tr.Cur != 0 { // the set is player 1's
		return
	}
	run := &a.run
	c := a.tr.GameP[0]
	score := a.tr.Score(0)
	if !run.started {
		*run = achRun{started: true, last: c, scene: c, score0: score, dinos0: a.tr.MonstersLeft(0)}
	}
	if a.b.Read(mdBall) == 0xcd {
		run.ball = true
	}
	if c.Crushed > run.last.Crushed { // an apple came down on someone
		run.drops++
		if run.drops >= 25 {
			a.ach.Unlock(21)
		}
		if n := c.Crushed - run.last.Crushed; n >= run.dinos0 && run.dinos0 > 0 {
			a.ach.Unlock(17)
		}
	}
	if c.BestDrop >= 4 {
		a.ach.Unlock(10)
	}
	if c.BestDrop >= 5 {
		a.ach.Unlock(11)
	}
	if c.Chains-run.scene.Chains >= 5 {
		a.ach.Unlock(12)
	}
	if c.Diamonds > run.last.Diamonds && !a.b.DiamondForced {
		a.ach.Unlock(13)
	}
	if a.b.Read(mdMuncher1) >= 0x40 && a.b.Read(mdMuncher2) >= 0x40 && a.b.Read(mdMuncher3) >= 0x40 {
		a.ach.Unlock(14)
	}
	if c.Extras >= 1 {
		a.ach.Unlock(8)
	}
	if c.Extras >= 2 {
		a.ach.Unlock(9)
	}
	if c.ByCherries >= 5 {
		a.ach.Unlock(15)
	}
	if c.ByMonsters >= 5 {
		a.ach.Unlock(16)
	}
	if c.Foods >= 10 {
		a.ach.Unlock(22)
	}

	// a scene finished
	if c.Scenes > run.last.Scenes {
		for _, s := range []struct{ n, id int }{{3, 1}, {6, 2}, {9, 3}, {10, 4}} {
			if c.Scenes >= s.n {
				a.ach.Unlock(s.id)
			}
		}
		if !run.ball {
			a.ach.Unlock(7)
		}
		if c.BallKills == run.scene.BallKills && c.Crushed == run.scene.Crushed {
			a.ach.Unlock(18)
		}
		got := score - run.score0
		run.scores = append(run.scores, got)
		if got >= 15000 {
			a.ach.Unlock(20)
		}
		if n := len(run.scores); n >= 3 && run.scores[n-1] >= 10000 && run.scores[n-2] >= 10000 && run.scores[n-3] >= 10000 {
			a.ach.Unlock(19)
		}
		run.scene, run.score0, run.ball = c, score, false
		run.dinos0, run.wait = 0, 180 // read once the next scene has set up
	}
	if run.wait > 0 {
		if run.wait--; run.wait == 0 {
			run.dinos0 = a.tr.MonstersLeft(0)
		}
	}

	switch {
	case score >= 100000:
		a.ach.Unlock(6)
		fallthrough
	case score >= 50000:
		a.ach.Unlock(5)
	}
	run.last = c
}
