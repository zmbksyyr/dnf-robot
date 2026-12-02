package pvf

import (
	"encoding/binary"
	"testing"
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
	if !r.OldStats || r.OldRandomMask != 49 || r.Strength != 10 || r.Intelligence != 10 || r.Spirit != 11 {
		t.Fatalf("old/current fields=%+v", r)
	}
	stats, known := items[0].InstanceResourceStats(239423)
	if !known || stats.HP != 96 || stats.Spirit != 11 {
		t.Fatalf("native pants bank=%+v known=%t", stats, known)
	}
}
