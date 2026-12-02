package pvf

import (
	"encoding/binary"
	"testing"

	"robot/internal/shared"
)

func TestEquipmentResourceExportRetainsOldStatPassAndCurrentValues(t *testing.T) {
	// Original pants 12472 has old intelligence/spirit 7/7 and current 10/11.
	// Its added strength 10 belongs to the later pass, after the resource bank.
	row := [34]uint32{12472, 100, 0, 0, 0, 7, 7, 0, 500}
	data := []byte{0xb0, 0xd0}
	for _, value := range row {
		data = append(data, 2)
		data = binary.LittleEndian.AppendUint32(data, value)
	}
	a := &pvfArchive{files: map[string]*pvfFile{
		"equipment/equipment.lst":                {Data: []byte("12472 `pants.equ`")},
		"equipment/pants.equ":                    {Data: []byte("[equipment type]\n`pants`\n[HP MAX]\n100\n[physical attack]\n10\n[magical attack]\n10\n[magical defense]\n11")},
		"equipment/oldequipmentstatinfolist.dat": {Data: data},
	}}
	items := extractItemList(a, "equipment/equipment.lst", "equipment/", false)
	if len(items) != 1 {
		t.Fatalf("items=%v", items)
	}
	r := items[0].Resources
	if !r.OldStats || r.OldRandomMask != 177 || r.Strength != 10 || r.Intelligence != 10 || r.Spirit != 11 {
		t.Fatalf("old/current fields=%+v", r)
	}
	stats, known := items[0].InstanceResourceStats(239423)
	if !known || stats.HP != 96 || stats.Spirit != 11 {
		t.Fatalf("native pants bank=%+v known=%t", stats, known)
	}
}

func TestEquipmentCombatExportKeepsOrdinaryAndAlternateValues(t *testing.T) {
	r := equipmentResources("[physical attack]\n29\n[physical defense]\n15\n[equipment physical attack]\n189\t172\n[equipment physical defense]\n600\t552\n[equipment magical attack]\n163\t148\n[equipment magical defense]\n912\t752")
	want := [2]shared.EquipmentCombatStats{
		{PhysicalAttack: 189, PhysicalDefense: 600, MagicalAttack: 163, MagicalDefense: 912},
		{PhysicalAttack: 172, PhysicalDefense: 552, MagicalAttack: 148, MagicalDefense: 752},
	}
	if r.Combat != want || r.Strength != 29 || r.Vitality != 15 {
		t.Fatalf("combat modes/primary stats=%+v want=%+v", r, want)
	}
}
