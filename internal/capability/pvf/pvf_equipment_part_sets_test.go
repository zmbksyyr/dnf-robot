package pvf

import "testing"

func TestPartSetExtractionKeepsValidSetsBesideIncompleteDefinitions(t *testing.T) {
	archive := &pvfArchive{files: map[string]*pvfFile{
		"etc/equipmentpartset.etc":                 {Data: []byte("#PVF_File\n[equipment part set] 2 `character/partset/upperset.equ` `hat` `[hat avatar]` 2 0 [/equipment part set]\n[equipment part set] 30052 `character/partset/chn_part_set_30052.equ` `hat` `[hat avatar]` 30052 0 [/equipment part set]\n[equipment part set] 30053 `character/partset/missing.equ` `hat` `[hat avatar]` 30053 0 [/equipment part set]")},
		"equipment/character/partset/upperset.equ": {Data: []byte("#PVF_File\n[piece set ability] 3 [MP MAX] 100 [/piece set ability]")},
		// The actual 30052 definition omits its closing piece-set marker.
		"equipment/character/partset/chn_part_set_30052.equ": {Data: []byte("#PVF_File\n[piece set ability] 8 [MP MAX] 150")},
	}}
	sets, known := extractEquipmentPartSets(archive)
	if !known || len(sets) != 3 || sets[0].AbilitiesUnknown || len(sets[0].Abilities) != 1 || !sets[1].AbilitiesUnknown || !sets[2].AbilitiesUnknown {
		t.Fatalf("unrelated incomplete definitions disabled valid set: known=%t sets=%+v", known, sets)
	}
}
