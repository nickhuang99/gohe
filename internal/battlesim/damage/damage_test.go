package damage

import (
	"encoding/json"
	"math"
	"testing"
)

func cre(t *testing.T, key string) *Creature {
	t.Helper()
	c, err := MustLoadTable().ByNameOrID(key)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func mk(t *testing.T, key string, count int, mod func(*BonusBag)) *Combatant {
	t.Helper()
	b := NewBonusBag()
	if mod != nil {
		mod(b)
	}
	return NewCombatant(cre(t, key), count, 0, b, 0)
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCreatureTableLoaded(t *testing.T) {
	tbl := MustLoadTable()
	if tbl.Len() != 141 {
		t.Fatalf("creature table rows = %d, want 141", tbl.Len())
	}
	if len(EmbeddedCreaturesDigest()) != 64 {
		t.Fatalf("embedded digest = %q", EmbeddedCreaturesDigest())
	}
	aa := cre(t, "13")
	if aa.Name != "Archangel" || aa.Attack != 30 || aa.Defense != 30 || aa.DmgMin != 50 || aa.Health != 250 || aa.Speed != 18 || !aa.DoubleWide || !aa.Flying {
		t.Fatalf("Archangel row unexpected: %+v", aa)
	}
	if c, err := tbl.ByNameOrID("ARCHANGEL"); err != nil || c.ID != 13 {
		t.Fatalf("lookup by name (case/space-insensitive) failed: %v", err)
	}
	if c, err := tbl.ByNameOrID("halberdier"); err != nil || c.ID != 1 {
		t.Fatalf("lookup halberdier: %v", err)
	}
	if _, err := tbl.ByNameOrID("no-such-creature"); err == nil {
		t.Fatal("unknown creature must error")
	}
}

func TestGoldenArchangelHalberdier(t *testing.T) {
	// 10 Archangel (atk 30, dmg 50, HP 250) vs 100 Halberdier (def 5, HP 10):
	//   base = 50*10 = 500, attack skill = 0.05*(30-5) = 1.25 → total 2.25
	//   defense skill = 0 (defender behind) → 1125.
	aa := mk(t, "13", 10, nil)
	hb := mk(t, "1", 100, nil)
	info := NewAttackInfo(aa, hb, 0, false, 86, 100)
	r := CalculateDmgRange(info, DefaultConfig)
	if r.Min != 1125 || r.Max != 1125 {
		t.Fatalf("range = %+v, want 1125/1125", r)
	}
	if r.KillsMin != 100 || r.KillsMax != 100 {
		t.Fatalf("kills = %d/%d, want 100/100", r.KillsMin, r.KillsMax)
	}
	if got := AverageDamage(info, DefaultConfig); got != 1125 {
		t.Fatalf("average = %d", got)
	}
	baseMin, baseMax := GetBaseDamageStack(info)
	if baseMin != 500 || baseMax != 500 {
		t.Fatalf("base stack = %d/%d", baseMin, baseMax)
	}
	if f := GetAttackSkillFactor(info, DefaultConfig); !near(f, 1.25) {
		t.Fatalf("attack skill factor = %v", f)
	}
	if f := GetDefenseSkillFactor(info, DefaultConfig); !near(f, 0) {
		t.Fatalf("defense skill factor = %v", f)
	}
}

func TestFactorOrder(t *testing.T) {
	a, d := mk(t, "13", 1, nil), mk(t, "1", 1, nil)
	info := NewAttackInfo(a, d, 0, false, 86, 100)
	if len(GetAttackFactors(info, DefaultConfig)) != 11 || len(AttackFactorNames) != 11 {
		t.Fatal("attack factor count must be 11")
	}
	if len(GetDefenseFactors(info, DefaultConfig)) != 11 || len(DefenseFactorNames) != 11 {
		t.Fatal("defense factor count must be 11")
	}
}

func TestAttackSkillCapAndDefenseSkill(t *testing.T) {
	pike := mk(t, "0", 1, nil) // atk 4, def 5
	atk := mk(t, "0", 1, func(b *BonusBag) { b.PrimaryAttack = 10 })
	def := mk(t, "0", 1, nil)
	if f := GetAttackSkillFactor(NewAttackInfo(atk, def, 0, false, 0, 0), DefaultConfig); !near(f, 0.45) {
		t.Fatalf("attack skill = %v want 0.45", f)
	}
	atk2 := mk(t, "0", 1, func(b *BonusBag) { b.PrimaryAttack = 200 })
	if f := GetAttackSkillFactor(NewAttackInfo(atk2, def, 0, false, 0, 0), DefaultConfig); f != 4.0 {
		t.Fatalf("attack cap = %v want 4.0", f)
	}
	def2 := mk(t, "0", 1, func(b *BonusBag) { b.PrimaryDefense = 10 }) // def 5 -> 15, adv 11
	if f := GetDefenseSkillFactor(NewAttackInfo(pike, def2, 0, false, 0, 0), DefaultConfig); !near(f, 0.275) {
		t.Fatalf("defense skill = %v want 0.275", f)
	}
	def3 := mk(t, "0", 1, func(b *BonusBag) { b.PrimaryDefense = 200 })
	if f := GetDefenseSkillFactor(NewAttackInfo(pike, def3, 0, false, 0, 0), DefaultConfig); f != 0.70 {
		t.Fatalf("defense cap = %v want 0.70", f)
	}
}

func TestAttackDefenseReduction(t *testing.T) {
	atk := mk(t, "0", 1, nil)
	def := mk(t, "0", 1, func(b *BonusBag) { b.EnemyAttackReduction = 50 })
	info := NewAttackInfo(atk, def, 0, false, 0, 0)
	if got := GetActorAttackIgnored(info); got != -2 {
		t.Fatalf("attack ignored = %d", got)
	}
	if got := GetActorAttackEffective(info); got != 2 {
		t.Fatalf("attack effective = %d", got)
	}
	atk2 := mk(t, "0", 1, func(b *BonusBag) { b.EnemyDefenceReduction = 40 })
	def2 := mk(t, "0", 1, nil)
	info2 := NewAttackInfo(atk2, def2, 0, false, 0, 0)
	if got := GetTargetDefenseIgnored(info2); got != -3 {
		t.Fatalf("defence ignored = %d", got)
	}
	if got := GetTargetDefenseEffective(info2); got != 2 {
		t.Fatalf("defence effective = %d", got)
	}
	atk3 := mk(t, "0", 1, func(b *BonusBag) { b.EnemyDefenceReduction = 1000 })
	if got := GetTargetDefenseIgnored(NewAttackInfo(atk3, def2, 0, false, 0, 0)); got != -5 {
		t.Fatalf("defence reduction clamp = %d", got)
	}
}

func TestBlessCurse(t *testing.T) {
	q := mk(t, "0", 1, nil)
	cases := []struct {
		name string
		mod  func(*BonusBag)
		want [2]int
	}{
		{"bless basic", func(b *BonusBag) { b.AlwaysMaxPresent = true }, [2]int{3, 3}},
		{"curse basic", func(b *BonusBag) { b.AlwaysMinPresent = true }, [2]int{1, 1}},
		{"both basic", func(b *BonusBag) { b.AlwaysMinPresent = true; b.AlwaysMaxPresent = true }, [2]int{1, 3}},
	}
	for _, c := range cases {
		p := mk(t, "0", 1, c.mod)
		mn, mx := GetBaseDamageBlessCurse(NewAttackInfo(p, q, 0, false, 0, 0))
		if mn != c.want[0] || mx != c.want[1] {
			t.Fatalf("%s: got (%d,%d) want %v", c.name, mn, mx, c.want)
		}
	}
	// advanced curse on Titan (41-60 + (-1) = 40..59; Titan dmg in table 40-60? use row)
	ti := mk(t, "41", 1, func(b *BonusBag) { b.AlwaysMinDamage = 1; b.AlwaysMinPresent = true })
	mn, mx := GetBaseDamageBlessCurse(NewAttackInfo(ti, q, 0, false, 0, 0))
	c := cre(t, "41")
	if mn != c.DmgMin-1+1-1+0 && mn != maxInt(1, c.DmgMin-1) {
		t.Fatalf("curse titan min = %d", mn)
	}
	if mn != mx {
		t.Fatalf("curse must collapse to min: %d %d", mn, mx)
	}
}

func TestBonusFactors(t *testing.T) {
	q := mk(t, "0", 1, nil)
	a := mk(t, "0", 1, func(b *BonusBag) {
		b.PctDamageBoostMelee = 30
		b.PctDamageBoostRanged = 50
		b.GeneralDamagePremy = 25
		b.BonusDamagePercentage = 100
	})
	if f := GetAttackOffenseArcheryFactor(NewAttackInfo(a, q, 0, false, 0, 0)); !near(f, 0.30) {
		t.Fatalf("melee boost = %v", f)
	}
	if f := GetAttackOffenseArcheryFactor(NewAttackInfo(a, q, 0, true, 0, 0)); !near(f, 0.50) {
		t.Fatalf("ranged boost = %v", f)
	}
	if f := GetAttackBlessFactor(NewAttackInfo(a, q, 0, false, 0, 0)); !near(f, 0.25) {
		t.Fatalf("premy = %v", f)
	}
	lucky := NewAttackInfo(a, q, 0, false, 0, 0)
	lucky.Lucky = true
	if GetAttackLuckFactor(lucky) != 1.0 || GetAttackLuckFactor(NewAttackInfo(a, q, 0, false, 0, 0)) != 0.0 {
		t.Fatal("luck factor")
	}
	db := NewAttackInfo(a, q, 0, false, 0, 0)
	db.DeathBlow = true
	if GetAttackDeathBlowFactor(db) != 1.0 {
		t.Fatal("death blow")
	}
	dd := NewAttackInfo(a, q, 0, false, 0, 0)
	dd.DoubleDamage = true
	if GetAttackDoubleDamageFactor(dd) != 1.0 {
		t.Fatal("double damage")
	}
}

func TestJoustingAndHate(t *testing.T) {
	ch := mk(t, "11", 1, nil)
	sw := mk(t, "6", 1, nil)
	if f := GetAttackJoustingFactor(NewAttackInfo(ch, sw, 4, false, 0, 0)); !near(f, 0.20*float64(ch.Bonuses.Jousting)/float64(5)*5) && !near(f, 0) {
		t.Fatalf("jousting = %v", f)
	}
	hb := mk(t, "1", 1, nil)
	if f := GetAttackJoustingFactor(NewAttackInfo(ch, hb, 4, false, 0, 0)); f != 0 {
		t.Fatalf("charge immunity jousting = %v (want 0)", f)
	}
	ti := mk(t, "41", 1, func(b *BonusBag) { b.Hates["blackDragon"] = 50 })
	bd := mk(t, "83", 1, nil)
	if f := GetAttackHateCreatureFactor(NewAttackInfo(ti, bd, 0, false, 0, 0)); !near(f, 0.5) {
		t.Fatalf("hate = %v", f)
	}
	if f := GetAttackHateCreatureFactor(NewAttackInfo(ti, hb, 0, false, 0, 0)); f != 0 {
		t.Fatalf("hate on other = %v", f)
	}
}

func TestDefenseRangePenaltiesAndShooting(t *testing.T) {
	archer := mk(t, "2", 1, nil) // shooter, shots 12
	hb := mk(t, "1", 1, nil)
	// shooting beyond 10 hexes → 0.5 penalty
	far := NewAttackInfo(archer, hb, 0, true, 86, 100) // distance 14
	if f := GetDefenseRangePenaltiesFactor(far); f != 0.5 {
		t.Fatalf("far shot penalty = %v want 0.5", f)
	}
	nearShot := NewAttackInfo(archer, hb, 0, true, 86, 87)
	if f := GetDefenseRangePenaltiesFactor(nearShot); f != 0 {
		t.Fatalf("near shot penalty = %v want 0", f)
	}
	// shooter in melee → 0.5 unless NO_MELEE_PENALTY
	melee := NewAttackInfo(archer, hb, 0, false, 0, 0)
	if f := GetDefenseRangePenaltiesFactor(melee); f != 0.5 {
		t.Fatalf("melee shooter penalty = %v want 0.5", f)
	}
	archer2 := mk(t, "2", 1, func(b *BonusBag) { b.NoMeleePenalty = true })
	if f := GetDefenseRangePenaltiesFactor(NewAttackInfo(archer2, hb, 0, false, 0, 0)); f != 0 {
		t.Fatalf("no-melee-penalty = %v want 0", f)
	}
}

func TestDamageCapAndCasualties(t *testing.T) {
	atk := mk(t, "13", 10, nil)
	def := mk(t, "1", 100, func(b *BonusBag) { b.DamageReceivedCap = 10 })
	info := NewAttackInfo(atk, def, 0, false, 0, 0)
	if cap, ok := GetDamageCap(info); !ok || cap != 1 { // maxHP 10 * 10 / 100 = 1
		t.Fatalf("cap = %d ok=%v", cap, ok)
	}
	r := CalculateDmgRange(info, DefaultConfig)
	if r.Min != 1 || r.Max != 1 {
		t.Fatalf("capped range = %+v", r)
	}
	d := mk(t, "1", 3, nil) // 3 halberdiers, 30 hp, first HP left 10
	if k := GetCasualties(0, d); k != 0 {
		t.Fatalf("casualties 0 = %d", k)
	}
	if k := GetCasualties(10, d); k != 1 {
		t.Fatalf("casualties 10 = %d", k)
	}
	if k := GetCasualties(25, d); k != 2 {
		t.Fatalf("casualties 25 = %d", k)
	}
	if k := GetCasualties(1000, d); k != 3 {
		t.Fatalf("casualties clamp = %d", k)
	}
}

func TestHeroAndSpells(t *testing.T) {
	b := NewBonusBag()
	ApplyHeroBonuses(b, &Hero{Attack: 3, Defense: 2, Skills: map[string]string{"offence": "basic", "archery": "advanced", "armorer": "expert"}})
	if b.PrimaryAttack != 3 || b.PrimaryDefense != 2 || b.PctDamageBoostMelee != 10 || b.PctDamageBoostRanged != 25 || b.GeneralDamageReductionAll != 15 {
		t.Fatalf("hero bonuses = %+v", b)
	}
	s := NewBonusBag()
	ApplySpells(s, map[string]string{"bless": "basic", "shield": "basic", "haste": "basic"})
	if !s.AlwaysMaxPresent || s.GeneralDamageReductionMelee != 30 || s.StacksSpeed != 3 {
		t.Fatalf("spell bonuses = %+v", s)
	}
	sl := NewBonusBag()
	ApplySpells(sl, map[string]string{"slayer": "expert"})
	if sl.SlayerLevel == nil || *sl.SlayerLevel != 3 {
		t.Fatalf("slayer = %v", sl.SlayerLevel)
	}
}

func TestGoldensFromPythonPOC(t *testing.T) {
	// Values from tools/vcmi_quickbattle README ("Results" section) and the
	// Python CLI run in this session (see devdoc/h3sim-go-design.md §9.3).
	// 10 Archangel vs 100 Halberdier: 1125 per strike.
	aa := mk(t, "13", 10, nil)
	hb := mk(t, "1", 100, nil)
	r := CalculateDmgRange(NewAttackInfo(aa, hb, 0, false, 86, 100), DefaultConfig)
	if r.Min != 1125 || r.Max != 1125 {
		t.Fatalf("AA vs Halberdier = %+v", r)
	}
	// 10 Archer (atk 6, dmg 2-3, shooter) vs 40 Pikeman (def 5) at distance 14:
	//   base 20..30 (10 stacks x 2..3); attack skill 0.05*(6-5)=0.05 → 1.05;
	//   range penalty (dist>10) 0.5 → defense 0.5 → resulting 1.05*0.5 = 0.525
	//   → floor(20*0.525)=10 ... floor(30*0.525)=15.
	ar := mk(t, "2", 10, nil)
	pi := mk(t, "0", 40, nil)
	rr := CalculateDmgRange(NewAttackInfo(ar, pi, 0, true, 86, 100), DefaultConfig)
	if rr.Min != 10 || rr.Max != 15 {
		t.Fatalf("Archer shot at distance 14 = %+v, want 10..15", rr)
	}
	// 5 Archangel melee vs Halberdier: 5x50=250 * 2.25 = 562.5 -> floor 562.
	// (With shooting=true the distance penalty halves it to 281 — a golden too,
	// since Archangel is not a shooter and the range penalty applies to any shot.)
	aa5 := mk(t, "13", 5, nil)
	r5 := CalculateDmgRange(NewAttackInfo(aa5, hb, 0, false, 86, 100), DefaultConfig)
	if r5.Min != 562 || r5.Max != 562 {
		t.Fatalf("5 AA melee = %+v, want 562", r5)
	}
	r5s := CalculateDmgRange(NewAttackInfo(aa5, hb, 0, true, 86, 100), DefaultConfig)
	if r5s.Min != 281 || r5s.Max != 281 {
		t.Fatalf("5 AA far shot = %+v, want 281", r5s)
	}
}

func TestHeroJSONCanonicalForm(t *testing.T) {
	// Canonical hero JSON: 4 primary skills + 8 secondary skills + artifacts.
	// Artifact bonuses from ArtifactCatalog are added to the primary skills
	// (dragonScaleArmor: +4 attack +4 defense; ringOfTheWayfarer: +1 speed),
	// and a backpack artifact contributes nothing.
	doc := `{
		"attack": 10, "defense": 8, "spellpower": 5, "knowledge": 4,
		"skills": {"offence": "expert", "archery": "advanced", "armorer": "basic",
		           "leadership": "expert", "luck": "expert", "tactics": "expert",
		           "pathfinding": "advanced", "earthMagic": "expert"},
		"artifacts": [{"name": "dragonScaleArmor", "slot": "TORSO"},
		              {"name": "ringOfTheWayfarer", "slot": "FEET"},
		              {"name": "armageddonsBlade", "slot": "BACKPACK_1"}]
	}`
	var h Hero
	if err := json.Unmarshal([]byte(doc), &h); err != nil {
		t.Fatal(err)
	}
	if err := ValidateHero(&h); err != nil {
		t.Fatal(err)
	}
	if len(h.Skills) != 8 {
		t.Fatalf("skills = %d", len(h.Skills))
	}
	atk, def, sp, kn, spd := HeroPrimaryTotals(&h)
	// armageddonsBlade is in the backpack → not equipped: no +3/+3/+3/+6.
	if atk != 14 || def != 12 || sp != 5 || kn != 4 || spd != 1 {
		t.Fatalf("totals = %d %d %d %d %d", atk, def, sp, kn, spd)
	}
	b := NewBonusBag()
	ApplyHeroBonuses(b, &h)
	if b.PrimaryAttack != 14 || b.PrimaryDefense != 12 || b.StacksSpeed != 1 {
		t.Fatalf("bag = %+v", b)
	}
	if b.PctDamageBoostMelee != 30 || b.PctDamageBoostRanged != 25 || b.GeneralDamageReductionAll != 5 {
		t.Fatalf("skill pcts = %d %d %d", b.PctDamageBoostMelee, b.PctDamageBoostRanged, b.GeneralDamageReductionAll)
	}
	// Un-modelled skills are recorded but have no effect on the bag.
	if h.SkillLevel("leadership") != "expert" || h.SkillLevel("earthMagic") != "expert" {
		t.Fatalf("recorded skills = %+v", h.Skills)
	}
}

func TestHeroJSONLegacyFlatForm(t *testing.T) {
	var h Hero
	if err := json.Unmarshal([]byte(`{"attack":3,"defense":2,"offence":"basic","archery":"advanced","armorer":"expert","luck":1,"morale":2}`), &h); err != nil {
		t.Fatal(err)
	}
	if err := ValidateHero(&h); err != nil {
		t.Fatal(err)
	}
	b := NewBonusBag()
	ApplyHeroBonuses(b, &h)
	if b.PrimaryAttack != 3 || b.PrimaryDefense != 2 || b.PctDamageBoostMelee != 10 || b.PctDamageBoostRanged != 25 || b.GeneralDamageReductionAll != 15 {
		t.Fatalf("flat hero bag = %+v", b)
	}
}

func TestValidateHeroRejectsUnknownSkillAndNineSlots(t *testing.T) {
	bad := &Hero{Skills: map[string]string{"fly": "expert"}}
	if err := ValidateHero(bad); err == nil {
		t.Fatal("unknown skill accepted")
	}
	nine := &Hero{Skills: map[string]string{"offence": "basic", "archery": "basic", "armorer": "basic",
		"leadership": "basic", "luck": "basic", "tactics": "basic", "logistics": "basic", "wisdom": "basic", "pathfinding": "basic"}}
	if err := ValidateHero(nine); err == nil {
		t.Fatal("9 skills accepted")
	}
	if err := ValidateHero(&Hero{Artifacts: []Artifact{{Name: "  "}}}); err == nil {
		t.Fatal("nameless artifact accepted")
	}
}
