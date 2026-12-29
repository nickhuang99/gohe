package h3m

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// Open reads path, gunzips it when it is gzip-compressed (uncompressed maps
// are accepted too) and parses it as a SoD (.h3m format 28) map.
func Open(path string) (*Map, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("h3m: %w", err)
	}
	return Parse(raw)
}

// Parse decodes a .h3m file's bytes (gzip-compressed or not).
func Parse(data []byte) (*Map, error) {
	payload, err := maybeGunzip(data)
	if err != nil {
		return nil, fmt.Errorf("h3m: %w", err)
	}
	r := &reader{b: payload}
	m, err := r.readMap()
	if err != nil {
		return nil, fmt.Errorf("h3m: %w", err)
	}
	return m, nil
}

// maybeGunzip decompresses data when it starts with the gzip magic 1f 8b;
// otherwise it returns data unchanged (the game accepts uncompressed maps).
func maybeGunzip(data []byte) ([]byte, error) {
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("gzip: %w", err)
		}
		defer zr.Close()
		out, err := io.ReadAll(zr)
		if err != nil {
			return nil, fmt.Errorf("gzip: %w", err)
		}
		return out, nil
	}
	return data, nil
}

// reader is a little-endian cursor over the uncompressed map bytes.
type reader struct {
	b   []byte
	pos int
	err error
	soD bool
}

func (r *reader) fail(msg string) {
	if r.err == nil {
		r.err = fmt.Errorf("%s at offset %d", msg, r.pos)
	}
}

func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || r.pos+n > len(r.b) {
		r.fail(fmt.Sprintf("truncated input: need %d bytes", n))
		return nil
	}
	s := r.b[r.pos : r.pos+n]
	r.pos += n
	return s
}

func (r *reader) u8() uint8 {
	s := r.take(1)
	if s == nil {
		return 0
	}
	return s[0]
}

func (r *reader) i8() int8 { return int8(r.u8()) }

func (r *reader) u16() uint16 {
	s := r.take(2)
	if s == nil {
		return 0
	}
	return binary.LittleEndian.Uint16(s)
}

func (r *reader) i16() int16 { return int16(r.u16()) }

func (r *reader) u32() uint32 {
	s := r.take(4)
	if s == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(s)
}

func (r *reader) i32() int32 { return int32(r.u32()) }

func (r *reader) boolean() bool { return r.u8() != 0 }

// string32 reads a uint32 length followed by that many bytes (trimmed of
// trailing NULs; bytes are kept verbatim — h3m strings are commonly
// code-page encoded, not UTF-8).
func (r *reader) string32() string {
	n := r.u32()
	if r.err != nil {
		return ""
	}
	if uint64(n) > uint64(len(r.b)-r.pos) {
		r.fail(fmt.Sprintf("string length %d exceeds remaining input", n))
		return ""
	}
	s := r.take(int(n))
	return trimNUL(string(s))
}

func trimNUL(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == 0 {
			return s[:i]
		}
	}
	return s
}

func (r *reader) skip(n int) { r.take(n) }

func (r *reader) bytes(n int) []byte { return r.take(n) }

func (r *reader) readMap() (*Map, error) {
	m := &Map{}
	m.Format = r.u32()
	if r.err != nil {
		return nil, r.err
	}
	switch m.Format {
	case FormatRoE, FormatAB, FormatSoD:
	default:
		return nil, fmt.Errorf("unknown map format %d (want 28 SoD, 21 AB or 14 RoE)", m.Format)
	}
	r.soD = m.Format == FormatSoD
	if err := r.readBasicInfo(m); err != nil {
		return nil, err
	}
	for i := 0; i < 8; i++ {
		p, err := r.readPlayerSpecs(m.Format)
		if err != nil {
			return nil, err
		}
		m.Players[i] = p
	}
	if err := r.readAdditionalInfo(m); err != nil {
		return nil, err
	}
	if err := r.readTiles(m); err != nil {
		return nil, err
	}
	if err := r.readTemplates(m); err != nil {
		return nil, err
	}
	if err := r.readObjects(m); err != nil {
		return nil, err
	}
	if err := r.readTimedEvents(m); err != nil {
		return nil, err
	}
	return m, nil
}

func (r *reader) readBasicInfo(m *Map) error {
	m.IsPlayable = r.boolean()
	sz := r.u32()
	m.Size = int(sz)
	m.HasTwoLevels = r.boolean()
	m.Levels = 1
	if m.HasTwoLevels {
		m.Levels = 2
	}
	m.Name = r.string32()
	m.Description = r.string32()
	m.Difficulty = r.u8()
	m.MaxHeroLevel = r.u8()
	if r.err != nil {
		return r.err
	}
	if m.Size <= 0 || m.Size > 255 {
		return fmt.Errorf("basic_info: invalid map_size %d", m.Size)
	}
	return nil
}

func (r *reader) readPlayerSpecs(format uint32) (PlayerSpecs, error) {
	var p PlayerSpecs
	p.CanBeHuman = r.boolean()
	p.CanBeComputer = r.boolean()
	p.Behavior = r.u8()
	if format == FormatSoD {
		p.HasCustomAlignments = r.u8()
	}
	copy(p.AllowedAlignments[:], r.bytes(2))
	p.AllowRandomAlign = r.u8()
	p.HasMainTown = r.boolean()
	if p.HasMainTown {
		p.MainTownGenerateHero = r.boolean()
		p.MainTownType = r.i8()
		p.MainTown = readCoordinates(r)
	}
	p.HasRandomHeroes = r.boolean()
	p.StartingHeroType = r.u8()
	if p.StartingHeroType != 0xFF {
		p.StartingHeroPortrait = r.u8()
		p.StartingHeroName = r.string32()
	}
	p.NumPlaceholderHeroes = r.u8()
	n := r.u32()
	if r.err != nil {
		return p, r.err
	}
	if n > 1024 {
		return p, fmt.Errorf("players: implausible num_heroes %d", n)
	}
	p.Heroes = make([]PlayerHero, 0, n)
	for i := uint32(0); i < n; i++ {
		var h PlayerHero
		h.Type = r.u8()
		h.Name = r.string32()
		p.Heroes = append(p.Heroes, h)
	}
	if r.err != nil {
		return p, r.err
	}
	return p, nil
}

func readCoordinates(r *reader) Coordinates {
	return Coordinates{X: r.u8(), Y: r.u8(), Z: r.u8()}
}

func (r *reader) readAdditionalInfo(m *Map) error {
	// Victory condition.
	vc := r.u8()
	if vc != 0xFF {
		r.boolean() // allow_normal_win
		r.boolean() // applies_to_computer
		switch vc {
		case 0: // AcquireArtifact
			r.i16()
		case 1: // AccumulateCreatures
			r.i16()
			r.i32()
		case 2: // AccumulateResources
			r.i8()
			r.i32()
		case 3: // UpgradeTown
			r.skip(3) // coordinates
			r.u8()
			r.u8()
		case 4, 5, 6, 7: // BuildGrail, DefeatHero, CaptureTown, DefeatMonster
			r.skip(3)
		case 8, 9, 11: // FlagDwellings, FlagMines, DefeatAllMonsters
			// no details
		case 10: // TransportArtifact
			r.u8() // artifact_type (readVictoryCondition reads it as an 8-bit int)
			r.skip(3)
		case 12: // SurviveBeyondATimeLimit
			r.i32()
		default:
			return fmt.Errorf("additional_info: invalid victory condition type %d at offset %d", vc, r.pos)
		}
	}
	// Loss condition.
	lc := r.u8()
	switch lc {
	case 0, 1: // LoseTown, LoseHero
		r.skip(3)
	case 2: // TimeExpires
		r.i16()
	case 0xFF:
	default:
		return fmt.Errorf("additional_info: invalid loss condition type %d at offset %d", lc, r.pos)
	}
	// Teams.
	numTeams := r.u8()
	if numTeams != 0 {
		r.skip(8)
	}
	// Heroes availability bitmask (20 bytes).
	r.skip(20)
	// Placeholder heroes.
	nPlace := r.u32()
	if r.err != nil {
		return r.err
	}
	m.NumPlaceholderHeroes = nPlace
	if nPlace > 4096 {
		return fmt.Errorf("additional_info: implausible num_placeholder_heroes %d", nPlace)
	}
	r.skip(int(nPlace))
	// Custom heroes (SoD).
	if m.Format == FormatSoD {
		nCustom := r.u8()
		for i := 0; i < int(nCustom); i++ {
			r.u8()       // type
			r.u8()       // portrait
			r.string32() // name
			r.u8()       // can_hire bitmask
		}
	}
	r.skip(31) // reserved
	// Disabled artifacts bitmask.
	switch m.Format {
	case FormatSoD:
		r.skip(18)
	case FormatAB:
		r.skip(17)
	}
	if m.Format == FormatSoD {
		r.skip(9) // disabled spells
		r.skip(4) // disabled skills
	}
	// Rumors.
	nRumors := r.u32()
	if r.err != nil {
		return r.err
	}
	if nRumors > 1<<20 {
		return fmt.Errorf("additional_info: implausible num_rumors %d", nRumors)
	}
	for i := uint32(0); i < nRumors; i++ {
		r.string32()
		r.string32()
	}
	// Heroes settings (SoD): 156 entries.
	if m.Format == FormatSoD {
		for i := 0; i < 156; i++ {
			if r.boolean() {
				r.readHeroSettings()
			}
		}
	}
	if r.err != nil {
		return r.err
	}
	return nil
}

func (r *reader) readHeroSettings() {
	if r.boolean() { // has_experience
		r.i32()
	}
	if r.boolean() { // has_secondary_skills
		n := r.u32()
		for i := uint32(0); i < n && r.err == nil; i++ {
			r.i8()
			r.i8()
		}
	}
	if r.boolean() { // has_artifacts
		r.readHeroArtifacts()
	}
	if r.boolean() { // has_biography
		r.string32()
	}
	r.u8()           // gender
	if r.boolean() { // has_spells
		r.skip(9)
	}
	if r.boolean() { // has_primary_skills
		r.skip(4)
	}
}

func (r *reader) readHeroArtifacts() HeroArtifacts {
	var a HeroArtifacts
	for i := 0; i < 19; i++ {
		a.Equipped[i] = r.i16()
	}
	n := r.u16()
	if r.err != nil {
		return a
	}
	a.Backpack = make([]int16, 0, n)
	for i := uint16(0); i < n; i++ {
		a.Backpack = append(a.Backpack, r.i16())
	}
	return a
}

func (r *reader) readTiles(m *Map) error {
	n := 0
	if m.Size > 0 {
		n = m.Levels * m.Size * m.Size
	}
	tiles := make([][][]Tile, m.Levels)
	for z := 0; z < m.Levels; z++ {
		tiles[z] = make([][]Tile, m.Size)
		for y := 0; y < m.Size; y++ {
			tiles[z][y] = make([]Tile, m.Size)
		}
	}
	for i := 0; i < n; i++ {
		var t Tile
		t.TerrainType = r.u8()
		t.TerrainSprite = r.u8()
		t.RiverType = r.u8()
		t.RiverSprite = r.u8()
		t.RoadType = r.u8()
		t.RoadSprite = r.u8()
		t.Flags = r.u8()
		if r.err != nil {
			return r.err
		}
		z := i / (m.Size * m.Size)
		rem := i % (m.Size * m.Size)
		y := rem / m.Size
		x := rem % m.Size
		tiles[z][y][x] = t
	}
	m.Tiles = tiles
	return nil
}

func (r *reader) readTemplates(m *Map) error {
	n := r.u32()
	if r.err != nil {
		return r.err
	}
	if n > 1<<20 {
		return fmt.Errorf("implausible num_objects_templates %d", n)
	}
	m.Templates = make([]Template, 0, n)
	for i := uint32(0); i < n; i++ {
		var t Template
		t.Def = r.string32()
		copy(t.Passability[:], r.bytes(6))
		copy(t.Actionability[:], r.bytes(6))
		copy(t.AllowedLandscapes[:], r.bytes(2))
		copy(t.LandscapeGroup[:], r.bytes(2))
		t.ObjectClass = r.u32()
		t.ObjectSubclass = r.u32()
		t.ObjectGroup = r.u8()
		t.IsGround = r.boolean()
		r.skip(16)
		if r.err != nil {
			return r.err
		}
		m.Templates = append(m.Templates, t)
	}
	return nil
}

func (r *reader) readObjects(m *Map) error {
	n := r.u32()
	if r.err != nil {
		return r.err
	}
	if n > 1<<24 {
		return fmt.Errorf("implausible num_objects %d", n)
	}
	m.Objects = make([]Object, 0, n)
	for i := uint32(0); i < n; i++ {
		var o Object
		c := readCoordinates(r)
		o.X, o.Y, o.Z = int(c.X), int(c.Y), int(c.Z)
		o.TemplateIdx = int(r.u32())
		r.skip(5) // reserved
		if r.err != nil {
			return r.err
		}
		if o.TemplateIdx < 0 || o.TemplateIdx >= len(m.Templates) {
			return fmt.Errorf("object %d: template_idx %d out of range (0..%d)", i, o.TemplateIdx, len(m.Templates)-1)
		}
		t := &m.Templates[o.TemplateIdx]
		o.Class = t.ObjectClass
		o.Subclass = t.ObjectSubclass
		o.Def = t.Def
		o.Owner = 0xFF
		o.Kind = propKindFor(t.ObjectClass, t.ObjectSubclass)
		if err := r.readObjectProps(&o); err != nil {
			return err
		}
		if o.Kind == PropHero && o.Hero != nil && o.Class == ClassHero {
			h := Hero{
				ObjectIndex:    int(i),
				X:              o.X,
				Y:              o.Y,
				Z:              o.Z,
				TemplateIdx:    o.TemplateIdx,
				Def:            o.Def,
				HeroProperties: *o.Hero,
			}
			m.Heroes = append(m.Heroes, h)
		}
		m.Objects = append(m.Objects, o)
	}
	return nil
}

// propKindFor maps an object class/subtype to its ObjectProperties variant,
// mirroring h3mtxt's getObjectPropertiesType.
func propKindFor(class, subclass uint32) PropKind {
	switch class {
	case 53, 220: // MINE, ABANDONED_MINE
		if subclass == 7 {
			return PropAbandonedMine
		}
		return PropTrivialOwnedObject
	case 5, 65, 66, 67, 68, 69:
		return PropArtifact
	case 26:
		return PropEvent
	case 33, 219:
		return PropGarrison
	case 36:
		return PropGrail
	case 34, 62, 70:
		return PropHero
	case 214:
		return PropHeroPlaceholder
	case 54, 71, 72, 73, 74, 75, 162, 163, 164:
		return PropMonster
	case 6:
		return PropPandorasBox
	case 215:
		return PropQuestGuard
	case 216:
		return PropRandomDwelling
	case 217:
		return PropRandomDwellingPresetLevel
	case 218:
		return PropRandomDwellingPresetAlignment
	case 76, 79:
		return PropResource
	case 81:
		return PropScholar
	case 83:
		return PropSeersHut
	case 88, 89, 90:
		return PropShrine
	case 59, 91:
		return PropSign
	case 93:
		return PropSpellScroll
	case 77, 98:
		return PropTown
	case 17, 20, 42, 87:
		return PropTrivialOwnedObject
	case 113:
		return PropWitchHut
	default:
		return PropNone
	}
}

func (r *reader) readObjectProps(o *Object) error {
	switch o.Kind {
	case PropNone:
		return nil
	case PropAbandonedMine:
		r.u8()
		r.skip(3)
	case PropArtifact:
		if r.boolean() {
			r.readGuardians()
		}
	case PropEvent:
		r.readEventBase()
		r.u8() // affected_players
		r.boolean()
		r.boolean()
		r.skip(4)
	case PropGarrison:
		o.Owner = r.u8()
		r.skip(3)
		r.readArmy()
		r.boolean()
		r.skip(8)
	case PropGrail:
		r.u8()
		r.skip(3)
	case PropHero:
		hp, err := r.readHeroProperties()
		if err != nil {
			return err
		}
		o.Hero = hp
	case PropHeroPlaceholder:
		o.Owner = r.u8()
		t := r.u8()
		if t == 0xFF {
			r.u8()
		}
	case PropMonster:
		mp, err := r.readMonsterProperties()
		if err != nil {
			return err
		}
		o.Monster = mp
	case PropPandorasBox:
		r.readEventBase()
	case PropQuestGuard:
		r.readQuest()
	case PropRandomDwelling:
		o.Owner = r.u8()
		r.skip(3)
		townID := r.u32()
		if townID == 0 {
			r.skip(2)
		}
		r.u8()
		r.u8()
	case PropRandomDwellingPresetAlignment:
		o.Owner = r.u8()
		r.skip(3)
		r.u8()
		r.u8()
	case PropRandomDwellingPresetLevel:
		o.Owner = r.u8()
		r.skip(3)
		townID := r.u32()
		if townID == 0 {
			r.skip(2)
		}
	case PropResource:
		if r.boolean() {
			r.readGuardians()
		}
		r.u32()
		r.skip(4)
	case PropScholar:
		rt := r.u8()
		switch rt {
		case 0, 1, 2:
			r.u8()
		case 0xFF:
			r.u8()
		default:
			return fmt.Errorf("scholar: invalid reward type %d at offset %d", rt, r.pos)
		}
		r.skip(6)
	case PropSeersHut:
		r.readQuest()
		r.readReward()
		r.skip(2)
	case PropShrine:
		r.u8()
		r.skip(3)
	case PropSign:
		o.Sign = r.string32()
		r.skip(4)
	case PropSpellScroll:
		if r.boolean() {
			r.readGuardians()
		}
		r.u8()
		r.skip(3)
	case PropTown:
		r.u32() // absod_id
		o.Owner = r.u8()
		if r.boolean() {
			r.string32()
		}
		if r.boolean() {
			r.readArmy()
		}
		r.u8() // formation
		if r.boolean() {
			r.skip(6) // is_built
			r.skip(6) // is_disabled
		} else {
			r.boolean() // has_fort
		}
		r.skip(9) // must_have_spell
		r.skip(9) // may_not_have_spell
		nEvents := r.u32()
		if r.err != nil {
			return r.err
		}
		for i := uint32(0); i < nEvents && r.err == nil; i++ {
			r.readTownEvent()
		}
		if r.err != nil {
			return r.err
		}
		if r.formatSoD() {
			r.u8() // alignment
		}
		r.skip(3)
	case PropTrivialOwnedObject:
		o.Owner = r.u8()
		r.skip(3)
	case PropWitchHut:
		r.skip(4)
	}
	if r.err != nil {
		return r.err
	}
	return nil
}

// formatSoD reports whether the map being read is SoD; stored on the reader
// while parsing objects (set by readMap).
func (r *reader) formatSoD() bool { return r.soD }

func (r *reader) readTownEvent() {
	// TimedEvent base.
	r.string32()
	r.string32()
	r.skip(28) // resources
	r.u8()     // affected players
	if r.formatSoD() {
		r.boolean()
	}
	r.boolean()
	r.i16()
	r.u16()
	r.skip(16)
	r.skip(6)  // buildings bitmask
	r.skip(14) // creature growth uint16[7]
	r.skip(4)
}

func (r *reader) readGuardians() {
	r.string32()
	if r.boolean() {
		r.readArmy()
	}
	r.skip(4)
}

func (r *reader) readArmy() {
	for i := 0; i < 7; i++ {
		r.i16()
		r.i16()
	}
}

func (r *reader) readEventBase() {
	if r.boolean() {
		r.readGuardians()
	}
	r.i32()    // experience
	r.i32()    // spell points
	r.i8()     // morale
	r.i8()     // luck
	r.skip(28) // resources
	r.skip(4)  // primary skills
	nSkills := r.u8()
	for i := 0; i < int(nSkills) && r.err == nil; i++ {
		r.i8()
		r.i8()
	}
	nArt := r.u8()
	for i := 0; i < int(nArt) && r.err == nil; i++ {
		r.i16()
	}
	nSpells := r.u8()
	for i := 0; i < int(nSpells) && r.err == nil; i++ {
		r.i8()
	}
	nCreat := r.u8()
	for i := 0; i < int(nCreat) && r.err == nil; i++ {
		r.i16()
		r.i16()
	}
	r.skip(8)
}

func (r *reader) readQuest() {
	qt := r.u8()
	switch qt {
	case 0: // None
	case 1: // Level
		r.i32()
	case 2: // PrimarySkills
		r.skip(4)
	case 3, 4: // DefeatHero, DefeatMonster
		r.u32()
	case 5: // Artifacts
		n := r.u8()
		r.skip(2 * int(n))
	case 6: // Creatures
		n := r.u8()
		for i := 0; i < int(n) && r.err == nil; i++ {
			r.i16()
			r.u16()
		}
	case 7: // Resources
		r.skip(28)
	case 8: // BeHero
		r.u8()
	case 9: // BePlayer
		r.u8()
	default:
		r.fail(fmt.Sprintf("quest: invalid quest type %d", qt))
		return
	}
	if qt != 0 {
		r.u32()
		r.string32()
		r.string32()
		r.string32()
	}
}

func (r *reader) readReward() {
	rt := r.u8()
	switch rt {
	case 0: // None
	case 1, 2: // Experience, SpellPoints
		r.i32()
	case 3, 4: // Morale, Luck
		r.i8()
	case 5: // Resource (typed quantity: int8 type + int32 quantity)
		r.i8()
		r.i32()
	case 6: // PrimarySkill
		r.u8()
		r.i8()
	case 7: // SecondarySkill
		r.i8()
		r.i8()
	case 8: // Artifact
		r.i16()
	case 9: // Spell
		r.i8()
	case 10: // Creatures
		r.i16()
		r.i16()
	default:
		r.fail(fmt.Sprintf("reward: invalid reward type %d", rt))
	}
}

func (r *reader) readHeroProperties() (*HeroProperties, error) {
	hp := &HeroProperties{}
	hp.AbsodID = r.u32()
	hp.Owner = r.u8()
	hp.Type = r.u8()
	hp.HasName = r.boolean()
	if hp.HasName {
		hp.Name = r.string32()
	}
	if r.formatSoD() {
		hp.HasExperience = r.boolean()
	} else {
		hp.HasExperience = true
	}
	if hp.HasExperience {
		hp.Experience = r.i32()
	}
	hp.HasPortrait = r.boolean()
	if hp.HasPortrait {
		hp.Portrait = r.u8()
	}
	hp.HasSecondarySkills = r.boolean()
	if hp.HasSecondarySkills {
		n := r.u32()
		if r.err != nil {
			return nil, r.err
		}
		if n > 1024 {
			return nil, fmt.Errorf("hero: implausible num_secondary_skills %d", n)
		}
		hp.SecondarySkills = make([]SecondarySkill, 0, n)
		for i := uint32(0); i < n; i++ {
			hp.SecondarySkills = append(hp.SecondarySkills, SecondarySkill{Type: r.i8(), Level: r.i8()})
		}
	}
	hp.HasCreatures = r.boolean()
	if hp.HasCreatures {
		for i := 0; i < 7; i++ {
			hp.Creatures[i] = CreatureStack{Type: r.i16(), Quantity: r.i16()}
		}
	}
	hp.Formation = r.u8()
	hp.HasArtifacts = r.boolean()
	if hp.HasArtifacts {
		hp.Artifacts = r.readHeroArtifacts()
	}
	hp.PatrolRadius = r.i8()
	hp.HasBiography = r.boolean()
	if hp.HasBiography {
		hp.Biography = r.string32()
	}
	hp.Gender = r.u8()
	if r.formatSoD() {
		hp.HasSpells = r.boolean()
		if hp.HasSpells {
			copy(hp.Spells[:], r.bytes(9))
		}
	} else {
		spell := r.i8()
		if spell != -2 { // Default
			hp.HasSpells = true
			if spell != -1 { // None
				idx := int(spell) / 8
				if idx >= 0 && idx < len(hp.Spells) {
					hp.Spells[idx] |= 1 << uint(uint8(spell)%8)
				}
			}
		}
	}
	if r.formatSoD() {
		hp.HasPrimarySkills = r.boolean()
		if hp.HasPrimarySkills {
			for i := 0; i < 4; i++ {
				hp.PrimarySkills[i] = r.i8()
			}
		}
	}
	r.skip(16) // reserved
	if r.err != nil {
		return nil, r.err
	}
	return hp, nil
}

func (r *reader) readMonsterProperties() (*MonsterProperties, error) {
	mp := &MonsterProperties{}
	mp.AbsodID = r.u32()
	mp.Quantity = r.u16()
	mp.Disposition = r.u8()
	mp.HasMessageAndTreasure = r.boolean()
	if mp.HasMessageAndTreasure {
		mp.Message = r.string32()
		for i := 0; i < 7; i++ {
			mp.Resources[i] = r.i32()
		}
		mp.Artifact = r.i16()
	}
	mp.NeverFlees = r.boolean()
	mp.DoesNotGrow = r.boolean()
	r.skip(2)
	if r.err != nil {
		return nil, r.err
	}
	return mp, nil
}

func (r *reader) readTimedEvents(m *Map) error {
	n := r.u32()
	if r.err != nil {
		return r.err
	}
	if n > 1<<20 {
		return fmt.Errorf("implausible num_timed_events %d", n)
	}
	m.TimedEvents = make([]TimedEvent, 0, n)
	for i := uint32(0); i < n; i++ {
		var e TimedEvent
		e.Name = r.string32()
		e.Message = r.string32()
		for j := 0; j < 7; j++ {
			e.Resources[j] = r.i32()
		}
		e.AffectedPlayers = r.u8()
		if m.Format == FormatSoD {
			e.AppliesToHuman = r.boolean()
		}
		e.AppliesToComputer = r.boolean()
		e.DayOfFirstOccurence = r.i16()
		e.RepeatAfterDays = r.u16()
		r.skip(16)
		if r.err != nil {
			return r.err
		}
		m.TimedEvents = append(m.TimedEvents, e)
	}
	// Trailing padding (124 bytes) — tolerated if missing? The spec says it's
	// always there; require at least the padding when the file is complete.
	r.skip(124)
	if r.err != nil {
		return r.err
	}
	// Trailing extra bytes beyond the spec padding are an error: it suggests a
	// format mismatch (e.g. HotA extensions).
	if r.pos != len(r.b) {
		return fmt.Errorf("trailing %d bytes after map padding (format mismatch?)", len(r.b)-r.pos)
	}
	return nil
}
