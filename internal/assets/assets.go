// Package assets loads the Mr. Do! ROM set (MAME "mrdo" layout) from a zip
// file or a folder. Nothing of Universal's is bundled with the program.
package assets

import (
	"archive/zip"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ROMs holds every region the board needs.
type ROMs struct {
	Main  []byte // 0x8000 program
	FG    []byte // 0x2000 foreground characters (gfx1: s8-09, u8-10)
	BG    []byte // 0x2000 background characters (gfx2: r8-08, n8-07)
	Spr   []byte // 0x2000 sprites (h5-05, k5-06)
	PROMs []byte // 0x80: palette high, palette low, sprite lookup, timing
}

type part struct {
	name   string
	region *[]byte
	offset int
	size   int
	crc    uint32
	alt    []string
}

// MissingError lists the ROM files that could not be found.
type MissingError struct{ Missing []string }

func (e *MissingError) Error() string {
	return "missing ROM files: " + strings.Join(e.Missing, ", ")
}

func (r *ROMs) parts() []part {
	return []part{
		{"a4-01.bin", &r.Main, 0x0000, 0x2000, 0x03dcfba2, []string{"d1.a4"}},
		{"c4-02.bin", &r.Main, 0x2000, 0x2000, 0x0ecdd39c, []string{"d2.c4"}},
		{"e4-03.bin", &r.Main, 0x4000, 0x2000, 0x358f5dc2, nil},
		{"f4-04.bin", &r.Main, 0x6000, 0x2000, 0xf4190cfc, []string{"d4.f4"}},
		{"s8-09.bin", &r.FG, 0x0000, 0x1000, 0xaa80c5b6, []string{"d9.s8"}},
		{"u8-10.bin", &r.FG, 0x1000, 0x1000, 0xd20ec85b, []string{"d10.u8"}},
		{"r8-08.bin", &r.BG, 0x0000, 0x1000, 0xdbdc9ffa, []string{"d8.r8"}},
		{"n8-07.bin", &r.BG, 0x1000, 0x1000, 0x4b9973db, []string{"d7.n8"}},
		{"h5-05.bin", &r.Spr, 0x0000, 0x1000, 0xe1218cc5, []string{"d5.h5"}},
		{"k5-06.bin", &r.Spr, 0x1000, 0x1000, 0xb1f68b04, []string{"d6.k5"}},
		{"u02--2.bin", &r.PROMs, 0x0000, 0x0020, 0x238a65d7, []string{"2_18s030.u2"}},
		{"t02--3.bin", &r.PROMs, 0x0020, 0x0020, 0xae263dc0, []string{"1_18s030.t2"}},
		{"f10--1.bin", &r.PROMs, 0x0040, 0x0020, 0x16ee4ca2, []string{"7603-5.e10"}},
	}
}

// Load reads the ROM set from one or more zip files or folders. Files are
// matched by CRC first (so renamed dumps work) and by name second.
func Load(paths ...string) (*ROMs, error) {
	files := map[string][]byte{}
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if st.IsDir() {
			ents, _ := os.ReadDir(p)
			for _, e := range ents {
				if e.IsDir() {
					continue
				}
				if d, err := os.ReadFile(filepath.Join(p, e.Name())); err == nil && len(d) <= 0x10000 {
					files[strings.ToLower(e.Name())] = d
				}
			}
			continue
		}
		zr, err := zip.OpenReader(p)
		if err != nil {
			continue
		}
		for _, f := range zr.File {
			if f.UncompressedSize64 > 0x10000 {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			d, err := io.ReadAll(rc)
			rc.Close()
			if err == nil {
				files[strings.ToLower(filepath.Base(f.Name))] = d
			}
		}
		zr.Close()
	}
	byCRC := map[uint32][]byte{}
	for _, d := range files {
		byCRC[crc32.ChecksumIEEE(d)] = d
	}
	r := &ROMs{
		Main: make([]byte, 0x8000), FG: make([]byte, 0x2000), BG: make([]byte, 0x2000),
		Spr: make([]byte, 0x2000), PROMs: make([]byte, 0x80),
	}
	var missing []string
	for _, p := range r.parts() {
		d, ok := byCRC[p.crc]
		if !ok {
			for _, n := range append([]string{p.name}, p.alt...) {
				if x, ok2 := files[n]; ok2 && len(x) == p.size {
					d, ok = x, true
					break
				}
			}
		}
		if !ok || len(d) != p.size {
			missing = append(missing, p.name)
			continue
		}
		copy((*p.region)[p.offset:], d)
	}
	if len(missing) > 0 {
		return nil, &MissingError{missing}
	}
	return r, nil
}
