package pvf

import (
	"encoding/json"
	"testing"
)

func TestEquipmentCatalogPreservesRuntimeCharacterItemCheck(t *testing.T) {
	a := &pvfArchive{files: map[string]*pvfFile{
		"equipment/equipment.lst":                              {Data: []byte("11286\t`character/common/jacket/harmor/checked.equ`\n10000\t`character/common/jacket/cloth/plain.equ`")},
		"equipment/character/common/jacket/harmor/checked.equ": {Data: []byte("[equipment type]\n`[coat]`\n20\n[minimum level]\n20\n[character item check]\n0 1 `coat`\n0 2 `coat`\n[/character item check]")},
		"equipment/character/common/jacket/cloth/plain.equ":    {Data: []byte("[equipment type]\n`[coat]`\n0\n[explain]\n`text mentioning [character item check] is not a declaration`")},
	}}
	items := extractItemList(a, "equipment/equipment.lst", "equipment/", false)
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	var exported []struct {
		ID                 int  `json:"id"`
		CharacterItemCheck bool `json:"character_item_check"`
	}
	if err := json.Unmarshal(data, &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported) != 2 || exported[0].ID != 10000 || exported[0].CharacterItemCheck || exported[1].ID != 11286 || !exported[1].CharacterItemCheck {
		t.Fatalf("runtime eligibility declaration lost or inferred from prose: %s", data)
	}
}
