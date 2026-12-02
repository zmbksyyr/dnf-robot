package shared

import "sync/atomic"

// Monster definitions contain authored PVF inputs. Frame delays precede native
// attack-speed/runtime modifiers; they are not wall-clock hit times or damage.
type MonsterDefinition struct {
	ID          uint32                   `json:"id"`
	Path        string                   `json:"path"`
	Level       []int                    `json:"level,omitempty"`
	AttackSpeed []int                    `json:"attack_speed,omitempty"`
	Motions     []MonsterMotion          `json:"motions,omitempty"`
	Attacks     []MonsterAttack          `json:"attacks,omitempty"`
	Combat      *MonsterCombatDefinition `json:"combat,omitempty"`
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

type monsterDefinitions struct {
	items map[uint32]MonsterDefinition
	base  [][24]int32
}

var monsterSnapshot atomic.Pointer[monsterDefinitions]

func SetMonsterDefinitions(definitions []MonsterDefinition) {
	SetMonsterCatalog(definitions, nil)
}

// SetMonsterCatalog publishes definitions and their ordinary base table together.
func SetMonsterCatalog(definitions []MonsterDefinition, base [][24]int32) {
	index := make(map[uint32]MonsterDefinition, len(definitions))
	for _, definition := range definitions {
		index[definition.ID] = definition
	}
	monsterSnapshot.Store(&monsterDefinitions{items: index, base: append([][24]int32(nil), base...)})
}

// Definitions are immutable after publication, like the other PVF catalogs.
func MonsterDefinitionForID(id uint32) (MonsterDefinition, bool) {
	index := monsterSnapshot.Load()
	if index == nil {
		return MonsterDefinition{}, false
	}
	definition, ok := index.items[id]
	return definition, ok
}
