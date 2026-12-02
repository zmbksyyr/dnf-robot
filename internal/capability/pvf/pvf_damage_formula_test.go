package pvf

import (
	"encoding/binary"
	"math"
	"path/filepath"
	"testing"

	"robot/internal/shared"
)

func TestDamageFormulaPreservesNativeConstantsAndReloadsWithoutPVF(t *testing.T) {
	t.Cleanup(func() { _ = shared.SetCharacterResourceDefinitions(nil) })
	want := shared.DamageFormulaConstants{250, 10000, 200, 10000, 3, .28, 250, 10000, 200, 10000, 3, .28, 105, .45, .3, .3, 250, 0, 250, 0, 2, 4, 5, 5, .004, .004, .01}
	archive := &pvfArchive{files: make(map[string]*pvfFile), stringList: []string{"[damage fomula constant]", "[next section]"}}
	data := []byte{0xb0, 0xd0, 5, 0, 0, 0, 0}
	for index, value := range want {
		var cell [5]byte
		cell[0] = 4
		binary.LittleEndian.PutUint32(cell[1:], math.Float32bits(value))
		if index == 0 || index == 2 {
			cell[0] = 2
			binary.LittleEndian.PutUint32(cell[1:], uint32(value))
		}
		data = append(data, cell[:]...)
	}
	data = append(data, 5, 1, 0, 0, 0)
	archive.files["etc/etcparameter.etc"] = &pvfFile{Data: data}
	definitions := extractCharacterResources(archive)
	if definitions.DamageFormula == nil || *definitions.DamageFormula != want {
		t.Fatalf("native constants changed: %+v", definitions.DamageFormula)
	}
	dir := t.TempDir()
	if err := WriteJSON(filepath.Join(dir, pvfCharacterResourceExportName), definitions); err != nil {
		t.Fatal(err)
	}
	if err := EnsureExports("", dir); err != nil {
		t.Fatal(err)
	}
	got, known := shared.CharacterDamageFormula()
	if !known || got != want {
		t.Fatalf("reloaded constants=%v known=%t", got, known)
	}
	// A caller's copy must not alter published combat definitions.
	got[0] = 1
	if got, _ := shared.CharacterDamageFormula(); got != want {
		t.Fatal("caller changed the published formula")
	}
	if err := EnsureExports("", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, known := shared.CharacterDamageFormula(); known {
		t.Fatal("missing catalog reused the previous source's formula")
	}
}
