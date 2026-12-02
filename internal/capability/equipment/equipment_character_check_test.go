package equipment

import (
	"encoding/binary"
	"math/rand"
	"testing"

	robotconfig "robot/internal/capability/robotconfig"
	"robot/internal/shared"
)

func TestGeneratedEquipmentReplacesUnresolvedCharacterItemChecks(t *testing.T) {
	// Native 11286 has the right job, level and full durability, but its
	// character-item check has no active replacement and rejects the item.
	checked := shared.EquipmentCatalogItem{ID: 11286, ItemType: 3, Level: 20, Durability: 40, CharacterItemCheck: true}
	plain := shared.EquipmentCatalogItem{ID: 10000, ItemType: 3, Level: 1, Durability: 28}
	items := []shared.EquipmentCatalogItem{checked, plain}
	rc := robotconfig.RuntimeConfig{EquipSlots: []int{3}}
	rng := rand.New(rand.NewSource(1))
	raw := make([]byte, 12*61)
	WriteEquipSlot(raw[2*61:3*61], checked, rng, SlotOptions{})
	byID := map[int]shared.EquipmentCatalogItem{checked.ID: checked, plain.ID: plain}
	if !EquipmentSlotsNeedRepair(raw, byID, 20, 0, rc) {
		t.Fatal("inactive native armor was accepted as a usable generated loadout")
	}
	repaired := BuildEquipmentSlots(items, 20, 0, rc, rng.Intn, func(f func(*rand.Rand)) error { f(rng); return nil })
	if got := binary.LittleEndian.Uint32(repaired[2*61+2:]); got != uint32(plain.ID) {
		t.Fatalf("selected unresolved high-level armor instead of ordinary fallback: %d", got)
	}
	if EquipmentSlotsNeedRepair(repaired, byID, 20, 0, rc) {
		t.Fatal("ordinary fallback does not produce a stable repaired loadout")
	}
}
