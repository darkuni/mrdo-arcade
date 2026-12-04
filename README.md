# Mr. Do!+ - widescreen native port

Universal's 1982 Mr. Do! as a native Go + Ebitengine program, re-laid-out for 16:9, with side-panel statistics
and the PCB's DIP switches on screen.

![Mr. Do!+ in widescreen, with the stats panels](docs/screenshot.png)

## How it works (honest version)

This is **not** a routine-by-routine rewrite. It is a native Go port of the whole board (Universal 8201): the
Z80 at 4.1 MHz, the two SN76489 sound chips, the two 32x32 character layers, the 64 sprites, the colour PROMs
and the protection PAL (handled the way MAME does). The original ROMs run unmodified on top of it, so the game
plays exactly like the cabinet, secrets and glitches included. The ROMs are never included and are loaded at
runtime.

## Files you need

**mrdo.zip** - your own copy of the MAME `mrdo` set. Put it next to the program, in a `roms` folder, the
working directory or your home folder, or drag it onto the exe. Files are matched by CRC, so renamed dumps
work. If anything is missing a window lists what.

## Controls

Arrows move (4-way, like the cabinet stick: the last direction pressed wins), Z / Space / Left Ctrl power ball,
5 coin (6 second chute), 1 / 2 start, L widescreen / original upright, P Mr. Do!+ panels on / off,
Tab DIP switches, F3 reset, F11 full screen, Esc quit.

**Gamepad:** D-pad / left stick move, A or B power ball, Select = coin, Start = 1 player, X or Y = 2 players,
right bumper = change view, left bumper = Mr. Do!+ panels, left stick click = DIP switches,
right stick click = reset, hold Select + Start for a second to quit.

## DIP switches

Click **DIP SWITCHES** at the bottom of the left panel (or press Tab). The button is greyed out while a game
is being played, because a switch change needs a reset, which would end the game; Tab still opens the
screen if you really want it. Both banks are drawn as they sit on the
board; click any switch to flip it, or click a setting to step through its values. Every setting is listed
with the switches it uses (from MAME's `mrdo` driver): difficulty, rack test, special, extra, cabinet, lives,
coin A, coin B.

The game reads the switches at start up, so after a change press the big **RESET** button (it flashes
"RESET TO APPLY CHANGES" until you do). RESET restarts the CPU like the reset on the PCB. **DEFAULTS** puts
the factory settings back. Your switches are saved with your settings. Keyboard: arrows move, Enter
changes. Gamepad: D-pad moves, A changes, B closes.

"Special" is the diamond chance. The game's spawn check (code at 50C9) rolls its random number when an apple
breaks and leaves a diamond 1 time in 512 on Easy, 1 in 2048 on Hard.

## Classic or Plus

The game itself is never changed - Plus only adds read-outs in the widescreen side panels. For the plain
original: **P** switches the panels off, **L** gives the original upright picture, or start with `-classic`.
`-plus` goes back to widescreen with panels.

Widescreen puts the 192x208 play field in the middle of a 384x216 canvas (an exact 5x at 1080p) and moves the
score, lives, EXTRA box, scene and top score into the side bars. Plus shows:

* **Left - this game** (following whose turn it is in a 2 player game): cherries, runs of 8 in a row (the 500
  bonus), power ball hits split into red monsters, blue escorts and alphamonsters, apple crushes, best drop
  (most monsters under one apple), food, diamonds, EXTRAs spelled, deaths.
* **Right - this scene**: cherries left, monsters left, EXTRA letters collected. **All time**: games, best
  score, best scene, scenes cleared and how (cherries, monsters, EXTRA, diamond), cherries, ball hits, apple
  crushes, best drop. Saved in `stats.json` next to the settings.

The counts come from the game's own code, not from guessing at score changes: every award goes through one
score routine (032A) and the caller says what happened; how a scene ended is read from where the game stores
the reason. The stats only watch, they never change the game.

## Secrets

Because it is the original program, both of Mr. Do!'s secrets work as they do on the cabinet: the
255-lives glitch and the very rare diamond that can appear where an apple breaks.

And one of ours: **Ctrl + Alt + Shift + D** arms a diamond under the next apple that breaks (press again to
disarm). It goes through the game's own spawn code, it just gets a winning roll once. A diamond made this way
counts in "this game" but not in your all-time records.

## Building

```
go build ./cmd/mrdo
```

Windows builds need no C compiler (`CGO_ENABLED=0 GOOS=windows go build -ldflags "-H=windowsgui" ./cmd/mrdo`).
Linux needs `libgl1-mesa-dev xorg-dev libasound2-dev`.

Development tools: `cmd/dev` (headless play, RAM recording) and `cmd/shot` (PNG screenshots of the widescreen
layout and the DIP screen).

## Releases

Publishing a GitHub release runs `.github/workflows/release.yml`, which builds `mrdo.exe` (Windows),
`MrDo-linux.tar.gz` (Linux x86_64, Steam Deck / SteamOS) and `MrDo-mac.zip` (universal macOS app).
