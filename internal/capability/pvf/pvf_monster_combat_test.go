package pvf

import (
	"encoding/binary"
	"path/filepath"
	"reflect"
	"testing"

	"robot/internal/shared"
)

func TestMonsterCombatTableExportReloadAndCapturedBank(t *testing.T) {
	t.Cleanup(func() { shared.SetMonsterDefinitions(nil) })
	row := [24]int32{1, 5, 5, 5, 5, 51, 45, 11, 14, 11, 14}
	data := []byte{0xb0, 0xd0}
	for _, value := range row {
		data = append(data, 2)
		data = binary.LittleEndian.AppendUint32(data, uint32(value))
	}
	archive := &pvfArchive{files: map[string]*pvfFile{
		"monster/commonmonsterbaseparameter.tbl": {Data: data},
		"monster/monster.lst":                    {Data: []byte("1 `goblin/goblin.mob`")},
		"monster/goblin/goblin.mob":              {Data: []byte("[ability category] `[HP MAX]` `*` 70 `[EQUIPMENT_PHYSICAL_ATTACK]` `*` 90 `[EQUIPMENT_PHYSICAL_DEFENSE]` `*` 90 `[EQUIPMENT_MAGICAL_ATTACK]` `*` 90 `[EQUIPMENT_MAGICAL_DEFENSE]` `*` 90 [/ability category]")},
	}}
	base := extractMonsterBaseParameters(archive)
	if !reflect.DeepEqual(base, [][24]int32{row}) {
		t.Fatalf("typed base row changed: %v", base)
	}
	filename := filepath.Join(t.TempDir(), pvfMonsterExportName)
	if err := WriteJSON(filename, monsterCatalog{Version: 1, Monsters: extractMonsters(archive), Base: base}); err != nil {
		t.Fatal(err)
	}
	if err := loadMonsterCatalog(filename); err != nil {
		t.Fatal(err)
	}
	definition, _ := shared.MonsterDefinitionForID(1)
	want := shared.MonsterCombatStats{Strength: 5, Intelligence: 5, PhysicalAttack: 9, PhysicalDefense: 12, MagicalAttack: 9, MagicalDefense: 12}
	stats, known := definition.AuthoredCombatStats(1)
	if !known || stats != want {
		t.Fatalf("ordinary level-one goblin bank: %+v known=%t", stats, known)
	}
	// A caller's table storage must not change a published runtime bank.
	shared.SetMonsterCatalog([]shared.MonsterDefinition{definition}, base)
	base[0][7] = 999
	if stats, _ := definition.AuthoredCombatStats(1); stats != want {
		t.Fatal("published table retained mutable caller storage")
	}
	for _, level := range []int{0, 2} {
		if _, known := definition.AuthoredCombatStats(level); known {
			t.Fatalf("level %d reused another level's row", level)
		}
	}
	// Old catalogs have no base table and cannot manufacture attack inputs.
	shared.SetMonsterDefinitions([]shared.MonsterDefinition{definition})
	if _, known := definition.AuthoredCombatStats(1); known {
		t.Fatal("missing table supplied an attack bank")
	}
	for _, text := range []string{"[ability category] [STRENGTH] `+` 5 [/ability category]", "[ability category] [EQUIPMENT_PHYSICAL_ATTACK] `*` 90 100 [/ability category]"} {
		tokens, _ := textDefinitionTokens(text)
		if monsterCombatDefinition(tokens) != nil {
			t.Fatal("unimplemented authored operation became a known bank")
		}
	}
}
