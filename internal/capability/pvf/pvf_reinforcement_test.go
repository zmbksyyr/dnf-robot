package pvf

import (
	"encoding/binary"
	"math"
	"path/filepath"
	"testing"

	"robot/internal/shared"
)

func TestReinforcementBinaryExportReloadAndPerItemTruncation(t *testing.T) {
	t.Cleanup(func() { _ = shared.SetCharacterResourceDefinitions(nil) })
	archive := &pvfArchive{files: make(map[string]*pvfFile)}
	var data = []byte{0xb0, 0xd0}
	section := func(tag string, values []float32) {
		for _, name := range []string{"[" + tag + "]", "[/" + tag + "]"} {
			index := len(archive.stringList)
			archive.stringList = append(archive.stringList, name)
			cell := []byte{5, 0, 0, 0, 0}
			binary.LittleEndian.PutUint32(cell[1:], uint32(index))
			data = append(data, cell...)
			if name[1] == '/' {
				continue
			}
			for _, value := range values {
				cell[0] = 4
				binary.LittleEndian.PutUint32(cell[1:], math.Float32bits(value))
				data = append(data, cell...)
			}
		}
	}
	section("level", []float32{8, 8, 8, 24})
	section("stat weights by rarity", []float32{.4, .7, 1, 1.25, 1.5, 1.1})
	// Native level-one row: alternate percentages must not enter ordinary mode.
	section("table", []float32{1, .09, 0, .165, 0, .6, 0, 1, 0, 3037, 1, 1, .018, .1, .033, .17, .6})
	archive.files["etc/upgrade.etc"] = &pvfFile{Data: data}
	definitions := extractCharacterResources(archive)
	if definitions.Reinforcement == nil || len(definitions.Reinforcement.Rows) != 1 || definitions.Reinforcement.Rows[0][13] != .1 {
		t.Fatalf("reinforcement table lost columns: %+v", definitions.Reinforcement)
	}
	dir := t.TempDir()
	if err := WriteJSON(filepath.Join(dir, pvfCharacterResourceExportName), definitions); err != nil {
		t.Fatal(err)
	}
	if err := EnsureExports("", dir); err != nil {
		t.Fatal(err)
	}
	item := shared.EquipmentCatalogItem{Grade: 70, Rarity: 4}
	// Truncate (70/8+1)*.09*1.5 = 1.31625 per armor piece.
	bonus, known := item.ReinforcementDefense(12, 1)
	if !known || bonus.PhysicalFlat != 1 || bonus.PhysicalPercent != 0 || bonus.MagicalFlat != 0 {
		t.Fatalf("ordinary armor=%+v known=%t", bonus, known)
	}
	bonus, known = item.ReinforcementDefense(17, 1)
	if !known || bonus.MagicalFlat != 2 || bonus.MagicalPercent != 0 || bonus.PhysicalFlat != 0 {
		t.Fatalf("ordinary accessory=%+v known=%t", bonus, known)
	}
	definitions.Reinforcement.Rows[0][1] = 999
	if bonus, _ := item.ReinforcementDefense(12, 1); bonus.PhysicalFlat != 1 {
		t.Fatal("input mutation changed published reinforcement")
	}
	if err := EnsureExports("", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, known := item.ReinforcementDefense(12, 1); known {
		t.Fatal("missing catalog reused prior reinforcement")
	}
}
