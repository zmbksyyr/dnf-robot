package scheduler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"

	equipcap "robot/internal/capability/equipment"
	robotcap "robot/internal/capability/robot"
	robotconfig "robot/internal/capability/robotconfig"
	"robot/internal/foundation/config"
	"robot/internal/foundation/layout"
	"robot/internal/shared"
)

type equipmentRepairTestDatabase struct {
	records []robotcap.EquipmentRecord
	saved   map[int][]byte
}

func (*equipmentRepairTestDatabase) Stats() sql.DBStats { return sql.DBStats{} }
func (*equipmentRepairTestDatabase) PingContext(context.Context) error {
	return nil
}
func (*equipmentRepairTestDatabase) QueryRowContext(context.Context, string, ...interface{}) *sql.Row {
	return nil
}
func (d *equipmentRepairTestDatabase) RobotEquipmentRecords() ([]robotcap.EquipmentRecord, error) {
	return d.records, nil
}
func (d *equipmentRepairTestDatabase) RepairEquipmentSlots(record robotcap.EquipmentRecord, raw []byte) (bool, error) {
	d.saved[record.Info.CID] = append([]byte(nil), raw...)
	return true, nil
}

func TestRepairRobotEquipmentWritesOnlyInvalidRecords(t *testing.T) {
	configDir := t.TempDir()
	paths := layout.New(configDir)
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	items := make([]shared.EquipmentCatalogItem, 0, 12)
	for slot := 1; slot <= 12; slot++ {
		items = append(items, shared.EquipmentCatalogItem{ID: 1000 + slot, ItemType: slot, Level: 50, Rarity: 3, Durability: 20, UseJob: []int{1}})
	}
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.PVFEquipment(), data, 0644); err != nil {
		t.Fatal(err)
	}
	rc := robotconfig.Default()
	raw := equipcap.BuildEquipmentSlots(items, 50, 1, rc, func(int) int { return 0 }, nil)
	// Reinforcement, enchant and instance bytes must survive a durability repair.
	copy(raw[6:10], []byte{9, 8, 7, 6})
	copy(raw[61+20:61+25], []byte{5, 4, 3, 2, 1})
	invalid := append([]byte(nil), raw...)
	binary.LittleEndian.PutUint16(invalid[11:13], 21)
	db := &equipmentRepairTestDatabase{
		records: []robotcap.EquipmentRecord{
			{Info: robotcap.Info{UID: 1, CID: 101, Level: 50, Job: 1}, Raw: raw},
			{Info: robotcap.Info{UID: 2, CID: 102, Level: 50, Job: 1}, Raw: invalid},
		},
		saved: make(map[int][]byte),
	}
	manager := NewRobotManager(db, &config.SysConfig{ConfigDir: configDir}, nil)
	manager.characterCacheInvalidate = func(int) error { return nil }
	result, err := manager.RepairRobotEquipment()
	if err != nil {
		t.Fatal(err)
	}
	if result.Scanned != 2 || result.Repaired != 1 || result.Invalidated != 1 {
		t.Fatalf("repair result=%+v, want scanned=2 repaired=1 invalidated=1", result)
	}
	if len(db.saved) != 1 || len(db.saved[102]) == 0 {
		t.Fatalf("saved records=%v, want cid 102 only", db.saved)
	}
	if !bytes.Equal(db.saved[102], raw) {
		t.Fatal("repair rerolled equipment or modified unrelated instance bytes")
	}
	if equipcap.EquipmentSlotsNeedRepair(db.saved[102], equipmentCatalogByID(items), 50, 1, rc) {
		t.Fatal("repaired equipment remains invalid")
	}
}

func TestRepairRobotEquipmentHonorsPersistedRequiredSkill(t *testing.T) {
	paths := layout.New(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	data := []byte(`[{"id":100,"item_type":1,"level":50,"use_job":[1],"required_skill":34},{"id":101,"item_type":1,"level":50,"use_job":[1]}]`)
	if err := os.WriteFile(paths.PVFEquipment(), data, 0644); err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, 12*61)
	binary.LittleEndian.PutUint32(raw[2:6], 100)
	skills := make([]byte, 408)
	skills[0], skills[1] = 34, 1
	// Feed persisted fields through JSON so the regression also proves that
	// the old record/catalog model silently discarded these requirements.
	recordsJSON, err := json.Marshal([]map[string]interface{}{
		{"Info": robotcap.Info{UID: 1, CID: 101, Level: 50, Job: 1, Grow: 2}, "Raw": raw, "SkillSlots": []byte(nil)},
		{"Info": robotcap.Info{UID: 2, CID: 102, Level: 50, Job: 1, Grow: 2}, "Raw": raw, "SkillSlots": skills},
	})
	if err != nil {
		t.Fatal(err)
	}
	var records []robotcap.EquipmentRecord
	if err := json.Unmarshal(recordsJSON, &records); err != nil {
		t.Fatal(err)
	}
	db := &equipmentRepairTestDatabase{records: records, saved: make(map[int][]byte)}
	manager := NewRobotManager(db, &config.SysConfig{ConfigDir: paths.Root}, nil)
	manager.characterCacheInvalidate = func(int) error { return nil }
	result, err := manager.RepairRobotEquipment()
	if err != nil {
		t.Fatal(err)
	}
	if result.Repaired != 1 || result.Invalidated != 1 || len(db.saved) != 1 {
		t.Fatalf("result=%+v saved=%v, want only missing-skill character repaired", result, db.saved)
	}
	if got := binary.LittleEndian.Uint32(db.saved[101][2:6]); got != 101 {
		t.Fatalf("replacement=%d, want unrestricted weapon101", got)
	}
}
