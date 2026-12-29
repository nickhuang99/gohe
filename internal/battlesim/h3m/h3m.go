// Package h3m parses Heroes of Might and Magic III .h3m adventure maps
// (Shadow of Death, format 28) using only the Go standard library.
//
// The format is the one documented in h3mtxt's doc/h3m_specification.MD
// (viewed as a specification; no h3mtxt code or binary is used at runtime).
//
// Open reads and gunzips a map file (uncompressed .h3m files are accepted
// too, as the game accepts them) and returns a fully parsed Map.
package h3m

import (
	"fmt"
	"strings"
)

// MapFormat values found in the first 4 bytes of an uncompressed .h3m.
const (
	FormatRoE uint32 = 0x0E // Restoration of Erathia
	FormatAB  uint32 = 0x15 // Armageddon's Blade
	FormatSoD uint32 = 0x1C // Shadow of Death (28)
)

// Hero object classes that carry hero properties.
const (
	ClassHero     uint32 = 34
	ClassPrison   uint32 = 62
	ClassRandHero uint32 = 70
)

// SecondarySkillTactics is the SecondarySkillType value of Tactics.
const SecondarySkillTactics int8 = 19

// TerrainWater is the TerrainType value of water.
const TerrainWater uint8 = 8

// Tile is one adventure-map tile.
type Tile struct {
	TerrainType   uint8
	TerrainSprite uint8
	RiverType     uint8
	RiverSprite   uint8
	RoadType      uint8
	RoadSprite    uint8
	Flags         uint8 // bit per TileFlag: 0 ter-x, 1 ter-y, 2 riv-x, 3 riv-y, 4 road-x, 5 road-y, 6 coast, 7 unknown
}

// Template is one entry of the map's object-template table.
type Template struct {
	Def               string
	Passability       [6]uint8 // 6 rows x 8 columns bit matrix (bit col of byte row; 1 = passable)
	Actionability     [6]uint8 // 6 rows x 8 columns bit matrix (1 = actionable)
	AllowedLandscapes [2]uint8
	LandscapeGroup    [2]uint8
	ObjectClass       uint32
	ObjectSubclass    uint32
	ObjectGroup       uint8
	IsGround          bool
}

// Bit reports bit col (0..7) of row (0..5) in a 6x8 sprite-tile bitmask.
func bit(row byte, col int) bool {
	if col < 0 || col > 7 {
		return false
	}
	return row&(1<<uint(col)) != 0
}

// Passable reports the passability bit at row (0..5), col (0..7) of the
// template's 6x8 sprite bitmap. Out-of-range indexes report false.
func (t *Template) Passable(row, col int) bool {
	if row < 0 || row >= 6 {
		return false
	}
	return bit(t.Passability[row], col)
}

// Actionable reports the actionability bit at row (0..5), col (0..7).
func (t *Template) Actionable(row, col int) bool {
	if row < 0 || row >= 6 {
		return false
	}
	return bit(t.Actionability[row], col)
}

// SecondarySkill is one hero secondary skill.
type SecondarySkill struct {
	Type  int8 // SecondarySkillType enum (19 = Tactics)
	Level int8 // 1 Basic, 2 Advanced, 3 Expert
}

// CreatureStack is one army slot (Type -1 = empty).
type CreatureStack struct {
	Type     int16
	Quantity int16
}

// HeroArtifacts is a hero's equipped slots and backpack.
type HeroArtifacts struct {
	Equipped [19]int16 // ArtifactType per slot (-1 = none); slot 18 (Misc5) is SoD only
	Backpack []int16
}

// HeroProperties is the parsed ObjectPropertiesHero structure.
type HeroProperties struct {
	AbsodID uint32
	Owner   uint8 // PlayerColor, 0xFF = imprisoned / none
	Type    uint8 // HeroType, 0xFF = random
	HasName bool
	Name    string

	HasExperience bool
	Experience    int32

	HasPortrait bool
	Portrait    uint8

	HasSecondarySkills bool
	SecondarySkills    []SecondarySkill

	HasCreatures bool
	Creatures    [7]CreatureStack

	Formation uint8

	HasArtifacts bool
	Artifacts    HeroArtifacts

	PatrolRadius int8

	HasBiography bool
	Biography    string

	Gender uint8

	HasSpells bool
	Spells    [9]uint8 // bitmask, 1 bit per SpellType

	HasPrimarySkills bool
	PrimarySkills    [4]int8 // Attack, Defense, SpellPower, Knowledge
}

// MonsterProperties is the parsed ObjectPropertiesMonster structure.
type MonsterProperties struct {
	AbsodID               uint32
	Quantity              uint16
	Disposition           uint8
	HasMessageAndTreasure bool
	Message               string
	Resources             [7]int32
	Artifact              int16
	NeverFlees            bool
	DoesNotGrow           bool
}

// PropKind names which ObjectProperties variant an Object carries.
type PropKind uint8

// Object property variants (see h3mtxt ObjectPropertiesType).
const (
	PropNone PropKind = iota
	PropAbandonedMine
	PropArtifact
	PropEvent
	PropGarrison
	PropGrail
	PropHero
	PropHeroPlaceholder
	PropMonster
	PropPandorasBox
	PropQuestGuard
	PropRandomDwelling
	PropRandomDwellingPresetAlignment
	PropRandomDwellingPresetLevel
	PropResource
	PropScholar
	PropSeersHut
	PropShrine
	PropSign
	PropSpellScroll
	PropTown
	PropTrivialOwnedObject
	PropWitchHut
)

// Object is one adventure-map object.
type Object struct {
	X, Y, Z     int
	TemplateIdx int
	Class       uint32 // copied from Templates[TemplateIdx].ObjectClass
	Subclass    uint32 // copied from Templates[TemplateIdx].ObjectSubclass
	Def         string // copied from Templates[TemplateIdx].Def
	Kind        PropKind
	Hero        *HeroProperties
	Monster     *MonsterProperties
	Sign        string
	Owner       uint8 // set for flaggable / trivial-owned objects, else 0xFF
}

// Hero is a hero object on the adventure map (template class 34, HERO).
type Hero struct {
	ObjectIndex int
	X, Y, Z     int
	TemplateIdx int
	Def         string
	HeroProperties
}

// TacticsLevel returns the Tactics secondary-skill proficiency of the hero:
// 0 none, 1 Basic, 2 Advanced, 3 Expert.
func (h *Hero) TacticsLevel() int {
	for _, sk := range h.SecondarySkills {
		if sk.Type == SecondarySkillTactics {
			return int(sk.Level)
		}
	}
	return 0
}

// TimedEvent is one global timed event.
type TimedEvent struct {
	Name                string
	Message             string
	Resources           [7]int32
	AffectedPlayers     uint8
	AppliesToHuman      bool
	AppliesToComputer   bool
	DayOfFirstOccurence int16
	RepeatAfterDays     uint16
}

// PlayerSpecs is one player's map-specification record.
type PlayerSpecs struct {
	CanBeHuman           bool
	CanBeComputer        bool
	Behavior             uint8
	HasCustomAlignments  uint8
	AllowedAlignments    [2]uint8
	AllowRandomAlign     uint8
	HasMainTown          bool
	MainTownGenerateHero bool
	MainTownType         int8
	MainTown             Coordinates
	HasRandomHeroes      bool
	StartingHeroType     uint8
	StartingHeroPortrait uint8
	StartingHeroName     string
	NumPlaceholderHeroes uint8
	Heroes               []PlayerHero
}

// PlayerHero is a named starting hero slot in PlayerSpecs.
type PlayerHero struct {
	Type uint8
	Name string
}

// Coordinates is a 3D map coordinate.
type Coordinates struct {
	X, Y, Z uint8
}

// Map is a parsed .h3m file.
type Map struct {
	Format uint32

	IsPlayable   bool
	Size         int // map width == height in tiles
	Levels       int // 1 or 2 (HasTwoLevels)
	HasTwoLevels bool
	Name         string
	Description  string
	Difficulty   uint8
	MaxHeroLevel uint8

	Players [8]PlayerSpecs

	Tiles       [][][]Tile // Tiles[z][y][x], len Levels x Size x Size
	Templates   []Template
	Objects     []Object
	Heroes      []Hero // HERO objects (template class 34), in map order
	TimedEvents []TimedEvent

	NumPlaceholderHeroes uint32
}

// TileAt returns the tile at (x,y,z). Out-of-range returns the zero Tile and
// false.
func (m *Map) TileAt(x, y, z int) (Tile, bool) {
	if z < 0 || z >= len(m.Tiles) || y < 0 || y >= len(m.Tiles[z]) || x < 0 || x >= len(m.Tiles[z][y]) {
		return Tile{}, false
	}
	return m.Tiles[z][y][x], true
}

// String renders a compact summary.
func (m *Map) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "h3m %q size=%dx%d levels=%d format=%d templates=%d objects=%d heroes=%d events=%d",
		m.Name, m.Size, m.Size, m.Levels, m.Format, len(m.Templates), len(m.Objects), len(m.Heroes), len(m.TimedEvents))
	return b.String()
}
