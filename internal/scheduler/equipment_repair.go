package scheduler

import (
	"bytes"
	"errors"
	"fmt"

	equipcap "robot/internal/capability/equipment"
	robotcap "robot/internal/capability/robot"
)

type robotEquipmentRepairRepository interface {
	RobotEquipmentRecords() ([]robotcap.EquipmentRecord, error)
	RepairEquipmentSlots(record robotcap.EquipmentRecord, raw []byte) (bool, error)
}

type EquipmentRepairResult struct {
	Scanned     int
	Repaired    int
	Invalidated int
}

func (m *RobotManager) RepairRobotEquipment() (EquipmentRepairResult, error) {
	repository, ok := m.database.(robotEquipmentRepairRepository)
	if !ok {
		return EquipmentRepairResult{}, nil
	}
	rc := m.loadRobotConfig()
	items := m.loadItemCatalogs().Equipment
	if len(items) == 0 {
		return EquipmentRepairResult{}, fmt.Errorf("equipment catalog is empty")
	}
	records, err := repository.RobotEquipmentRecords()
	if err != nil {
		return EquipmentRepairResult{}, err
	}
	result := EquipmentRepairResult{Scanned: len(records)}
	var repairErr error
	for _, record := range records {
		eligible := equipcap.FilterByLearnedSkills(items, record.SkillSlots)
		itemsByID := equipmentCatalogByID(eligible)
		raw := equipcap.RepairEquipmentSlots(record.Raw, eligible, itemsByID, record.Info.Level, record.Info.Job, rc, m.randIntn, m.withRand)
		if bytes.Equal(record.Raw, raw) {
			continue
		}
		if equipcap.EquipmentSlotsNeedRepair(raw, itemsByID, record.Info.Level, record.Info.Job, rc) {
			repairErr = errors.Join(repairErr, fmt.Errorf("cannot build valid equipment for uid=%d cid=%d level=%d job=%d", record.Info.UID, record.Info.CID, record.Info.Level, record.Info.Job))
			continue
		}
		changed, err := repository.RepairEquipmentSlots(record, raw)
		if err != nil {
			repairErr = errors.Join(repairErr, fmt.Errorf("repair equipment uid=%d cid=%d: %w", record.Info.UID, record.Info.CID, err))
			continue
		}
		if !changed {
			continue
		}
		result.Repaired++
		if err := m.invalidateCharacterCache(record.Info.UID); err != nil {
			repairErr = errors.Join(repairErr, fmt.Errorf("invalidate repaired equipment uid=%d: %w", record.Info.UID, err))
			continue
		}
		result.Invalidated++
	}
	robotLogf("[EquipmentRepair] scanned=%d repaired=%d invalidated=%d\n", result.Scanned, result.Repaired, result.Invalidated)
	return result, repairErr
}
