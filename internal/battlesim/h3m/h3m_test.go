package h3m

import (
	"os"
	"testing"
)

// Real map paths used by the integration checks. Maps are 3-10 MB and are NOT
// committed to the repository: a missing file skips the assertion instead of
// failing (skip-if-missing), while a present file must parse to the exact
// numbers recorded in devdoc/GH-strategy-map-battlefield-study.md §0/§2.
const (
	adiadoPath = "/home/nick/workspace/h3m-raw/heroesportal/Adiado.h3m"
	littlePath = "/home/nick/workspace/h3m-raw/heroesportal/Little Labyrinth.h3m"
)

func openReal(t *testing.T, path string) *Map {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Skipf("real map not present (%s): %v", path, err)
	}
	m, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%s): %v", path, err)
	}
	return m
}

func TestOpenAdiado(t *testing.T) {
	m := openReal(t, adiadoPath)
	if m.Format != FormatSoD {
		t.Errorf("Format = %d, want %d (SoD 28)", m.Format, FormatSoD)
	}
	if m.Size != 144 {
		t.Errorf("Size = %d, want 144", m.Size)
	}
	if m.Levels != 2 {
		t.Errorf("Levels = %d, want 2", m.Levels)
	}
	if len(m.Tiles) != 2 || len(m.Tiles[0]) != 144 || len(m.Tiles[0][0]) != 144 {
		t.Fatalf("Tiles shape = %dx%dx%d, want 2x144x144", len(m.Tiles), len(m.Tiles[0]), len(m.Tiles[0][0]))
	}
	if len(m.Templates) != 909 {
		t.Errorf("Templates = %d, want 909", len(m.Templates))
	}
	if len(m.Objects) != 9422 {
		t.Errorf("Objects = %d, want 9422", len(m.Objects))
	}
	if len(m.Heroes) != 37 {
		t.Errorf("Heroes = %d, want 37", len(m.Heroes))
	}
	// Hero at (50,68,0) (the R4 framing sample hero).
	found := false
	for _, h := range m.Heroes {
		if h.X == 50 && h.Y == 68 && h.Z == 0 {
			found = true
			if h.Owner != 1 {
				t.Errorf("hero(50,68,0).Owner = %d, want 1", h.Owner)
			}
			if h.Type != 23 {
				t.Errorf("hero(50,68,0).Type = %d, want 23", h.Type)
			}
			if h.Experience != 48279 {
				t.Errorf("hero(50,68,0).Experience = %d, want 48279", h.Experience)
			}
			if len(h.SecondarySkills) != 8 {
				t.Errorf("hero(50,68,0) skills = %d, want 8", len(h.SecondarySkills))
			}
			if h.TacticsLevel() != 0 {
				t.Errorf("hero(50,68,0) TacticsLevel = %d, want 0 (no tactics skill)", h.TacticsLevel())
			}
		}
	}
	if !found {
		t.Error("hero at (50,68,0) not found among the 37 heroes")
	}
	// 23 of the 37 HERO (class 34) objects carry custom creatures. The other
	// 3 hero-property objects are PRISON (class 62) and are not in Heroes.
	withCreatures := 0
	for _, h := range m.Heroes {
		if h.HasCreatures {
			withCreatures++
		}
	}
	if withCreatures != 23 {
		t.Errorf("heroes with custom creatures = %d, want 23", withCreatures)
	}
	prisons := 0
	for i := range m.Objects {
		if m.Objects[i].Class == ClassPrison {
			prisons++
		}
	}
	if prisons != 3 {
		t.Errorf("PRISON (class 62) objects = %d, want 3", prisons)
	}
	// Templates' passability is a 6x8 bitmap: template 0 (AVWmrnd0.def) has
	// bytes [255,255,255,255,255,127] meaning row 5 bit 7 is the only blocked bit.
	if got := m.Templates[0].Def; got != "AVWmrnd0.def" {
		t.Errorf("Templates[0].Def = %q, want AVWmrnd0.def", got)
	}
	if !m.Templates[0].Passable(0, 0) {
		t.Error("Templates[0] row 0 col 0 should be passable")
	}
	if m.Templates[0].Passable(5, 7) {
		t.Error("Templates[0] row 5 col 7 should be blocked (byte 127)")
	}
	if !m.Templates[0].Passable(5, 6) {
		t.Error("Templates[0] row 5 col 6 should be passable")
	}
	// Tiles: level 0 has water and grass terrain present.
	water, grass := 0, 0
	for y := 0; y < m.Size; y++ {
		for x := 0; x < m.Size; x++ {
			switch m.Tiles[0][y][x].TerrainType {
			case TerrainWater:
				water++
			case 2: // grass
				grass++
			}
		}
	}
	if water == 0 || grass == 0 {
		t.Errorf("level 0 terrain: water=%d grass=%d, want both > 0", water, grass)
	}
}

func TestOpenLittleLabyrinth(t *testing.T) {
	m := openReal(t, littlePath)
	if m.Size != 36 {
		t.Errorf("Size = %d, want 36", m.Size)
	}
	if m.Levels != 2 {
		t.Errorf("Levels = %d, want 2", m.Levels)
	}
	if len(m.Templates) != 98 {
		t.Errorf("Templates = %d, want 98", len(m.Templates))
	}
	if len(m.Objects) != 566 {
		t.Errorf("Objects = %d, want 566", len(m.Objects))
	}
	if len(m.Heroes) != 2 {
		t.Errorf("Heroes = %d, want 2", len(m.Heroes))
	}
	if len(m.Heroes) != 2 {
		return
	}
	// Hero 1: (17,34,0) owner 3, type 102, 3 skills (Logistics 1, Offense 2, Armorer 1), 7 troop slots.
	h0 := m.Heroes[0]
	if h0.X != 17 || h0.Y != 34 || h0.Z != 0 {
		t.Errorf("hero0 = (%d,%d,%d), want (17,34,0)", h0.X, h0.Y, h0.Z)
	}
	if h0.Owner != 3 || h0.Type != 102 {
		t.Errorf("hero0 owner/type = %d/%d, want 3/102", h0.Owner, h0.Type)
	}
	if len(h0.SecondarySkills) != 3 {
		t.Fatalf("hero0 skills = %d, want 3", len(h0.SecondarySkills))
	}
	if h0.SecondarySkills[0] != (SecondarySkill{Type: 2, Level: 1}) {
		t.Errorf("hero0 skill[0] = %+v, want {2 1}", h0.SecondarySkills[0])
	}
	if h0.Creatures[0] != (CreatureStack{Type: 142, Quantity: 30}) {
		t.Errorf("hero0 creature[0] = %+v, want {142 30}", h0.Creatures[0])
	}
	if h0.Creatures[1].Type != -1 {
		t.Errorf("hero0 creature[1] = %+v, want empty slot (-1)", h0.Creatures[1])
	}
	// Hero 2: (28,30,1) owner 0, type 82, has Tactics at Advanced (type 19 level 2).
	h1 := m.Heroes[1]
	if h1.X != 28 || h1.Y != 30 || h1.Z != 1 {
		t.Errorf("hero1 = (%d,%d,%d), want (28,30,1)", h1.X, h1.Y, h1.Z)
	}
	if h1.Owner != 0 || h1.Type != 82 {
		t.Errorf("hero1 owner/type = %d/%d, want 0/82", h1.Owner, h1.Type)
	}
	if h1.TacticsLevel() != 2 {
		t.Errorf("hero1 TacticsLevel = %d, want 2 (Advanced)", h1.TacticsLevel())
	}
	if h1.Creatures[3] != (CreatureStack{Type: 79, Quantity: 100}) {
		t.Errorf("hero1 creature[3] = %+v, want {79 100}", h1.Creatures[3])
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	if _, err := Parse([]byte("not an h3m file")); err == nil {
		t.Fatal("Parse(garbage) succeeded, want error")
	}
	// Valid gzip header wrapping garbage: the inner format check must fail.
	if _, err := Parse([]byte{0x1f, 0x8b, 0x08, 0, 0, 0, 0, 0, 0, 3, 0}); err == nil {
		t.Fatal("Parse(broken gzip) succeeded, want error")
	}
}
