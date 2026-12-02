package shared

import (
	"slices"
	"sync/atomic"
)

type CharacterAnimations struct {
	Job     int           `json:"job"`
	Waiting MonsterMotion `json:"waiting"`
}

type characterAnimationSnapshot struct {
	standingDamage map[int][]AnimationBox
}

var characterAnimations atomic.Pointer[characterAnimationSnapshot]

func SetCharacterAnimations(definitions []CharacterAnimations) {
	snapshot := &characterAnimationSnapshot{standingDamage: make(map[int][]AnimationBox)}
	for _, definition := range definitions {
		boxes, known := stableCharacterDamageBoxes(definition.Waiting)
		if known {
			snapshot.standingDamage[definition.Job] = boxes
		}
	}
	characterAnimations.Store(snapshot)
}

// Standing does not supply an animation phase. Only publish geometry that is
// identical in every authored waiting frame. Movement and attack states need
// their own animation rather than inheriting these boxes.
func stableCharacterDamageBoxes(motion MonsterMotion) ([]AnimationBox, bool) {
	if !motion.Known || len(motion.Frames) == 0 {
		return nil, false
	}
	var boxes []AnimationBox
	first := true
	for _, frame := range motion.Frames {
		var current []AnimationBox
		for _, box := range frame.Boxes {
			if box.Kind == 14 {
				current = append(current, box)
			}
		}
		if !first && !slices.Equal(boxes, current) {
			return nil, false
		}
		boxes, first = current, false
	}
	return boxes, true
}

// Returned catalog geometry is immutable, like monster animation definitions.
func CharacterStandingDamageBoxes(job int) ([]AnimationBox, bool) {
	snapshot := characterAnimations.Load()
	if snapshot == nil {
		return nil, false
	}
	boxes, known := snapshot.standingDamage[job]
	return boxes, known
}
