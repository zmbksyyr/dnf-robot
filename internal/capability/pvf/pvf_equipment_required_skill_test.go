package pvf

import (
	"encoding/json"
	"testing"
)

func TestEquipmentCatalogPreservesRequiredSkill(t *testing.T) {
	a := &pvfArchive{files: map[string]*pvfFile{
		"equipment/equipment.lst":                                  {Data: []byte("30225\t`character/fighter/weapon/boxglove/required.equ`")},
		"equipment/character/fighter/weapon/boxglove/required.equ": {Data: []byte("[equipment type]\n`[weapon]`\n[usable job]\n`[fighter]`\n[/usable job]\n[required skill]\n34\n[minimum level]\n20\n[grade]\n22")},
	}}
	items := extractItemList(a, "equipment/equipment.lst", "equipment/", false)
	if len(items) != 1 {
		t.Fatalf("exported items=%v", items)
	}
	data, err := json.Marshal(items[0])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["required_skill"] != float64(34) {
		t.Fatalf("required skill lost from exported catalog: %s", data)
	}
	if fields["grade"] != float64(22) || fields["level"] != float64(20) {
		t.Fatalf("equipment grade and wearing level conflated: %s", data)
	}
}
