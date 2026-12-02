package shared

import "sync/atomic"

// Monster definitions contain authored PVF inputs. Frame delays precede native
// attack-speed/runtime modifiers; they are not wall-clock hit times or damage.
type MonsterDefinition struct {
	ID          uint32          `json:"id"`
	Path        string          `json:"path"`
	Level       []int           `json:"level,omitempty"`
	AttackSpeed []int           `json:"attack_speed,omitempty"`
	Motions     []MonsterMotion `json:"motions,omitempty"`
	Attacks     []MonsterAttack `json:"attacks,omitempty"`
}

type MonsterMotion struct {
	Animation string           `json:"animation"`
	Frames    []AnimationFrame `json:"frames,omitempty"`
	Loop      int              `json:"loop"`
	Known     bool             `json:"known"`
}

// Attack-info and motion indices are separate native lists. A scripted state
// may select different entries; do not zip the two lists or discard empty slots.
type MonsterAttack struct {
	Path string `json:"path"`
	Info string `json:"info,omitempty"`
}

type AnimationFrame struct {
	DelayMS int            `json:"delay_ms"`
	Boxes   []AnimationBox `json:"boxes,omitempty"`
}

type AnimationBox struct {
	Kind uint16 `json:"kind"` // 14: damage box; 15: attack box.
	X    int32  `json:"x"`
	Y    int32  `json:"y"`
	Z    int32  `json:"z"`
	W    int32  `json:"w"`
	H    int32  `json:"h"`
	D    int32  `json:"d"`
}

var monsterSnapshot atomic.Pointer[map[uint32]MonsterDefinition]

func SetMonsterDefinitions(definitions []MonsterDefinition) {
	index := make(map[uint32]MonsterDefinition, len(definitions))
	for _, definition := range definitions {
		index[definition.ID] = definition
	}
	monsterSnapshot.Store(&index)
}

// Definitions are immutable after publication, like the other PVF catalogs.
func MonsterDefinitionForID(id uint32) (MonsterDefinition, bool) {
	index := monsterSnapshot.Load()
	if index == nil {
		return MonsterDefinition{}, false
	}
	definition, ok := (*index)[id]
	return definition, ok
}
