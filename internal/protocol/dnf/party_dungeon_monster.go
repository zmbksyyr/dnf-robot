package dnf

import (
	"time"

	foundationlog "robot/internal/foundation/log"
	"robot/internal/shared"
)

// These are predictions from the received state and authored animation. Native
// scripts and status effects can change the speed; a predicted box is not a hit.
type partyMonsterAnimation struct {
	frame    int
	startMS  int
	endMS    int
	rate     float32
	known    bool
	finished bool
}

func (monster *partyDungeonMonsterState) predictAnimation(now time.Time) partyMonsterAnimation {
	motion, known := monster.authoredAttackMotion()
	speed := monster.definition.AttackSpeed
	if !known || monster.stateAt.IsZero() || now.Before(monster.stateAt) || motion.Loop != 0 ||
		len(speed) != 2 || speed[0] <= 0 || speed[0] != speed[1] {
		return partyMonsterAnimation{}
	}
	// The native monster speed setter multiplies the fixed PVF stat by 0.1.
	// Level-dependent stats and runtime modifiers need their own observed input.
	animation := partyMonsterAnimation{frame: -1, rate: float32(speed[0]) * 0.1, known: true, finished: true}
	elapsedMS := now.Sub(monster.stateAt).Milliseconds()
	for frame, definition := range motion.Frames {
		// Native 0x5ba3a0 does float32 multiply/divide and truncates each frame,
		// then 0x10981d0 accumulates those integer delays.
		delay := int(float32(float32(definition.DelayMS)*100) / animation.rate)
		animation.startMS = animation.endMS
		animation.endMS += delay
		if elapsedMS < int64(animation.endMS) {
			animation.frame, animation.finished = frame, false
			return animation
		}
	}
	return animation
}

func (monster *partyDungeonMonsterState) predictedFrame() (shared.AnimationFrame, bool) {
	animation := monster.animation
	if !animation.known || animation.finished {
		return shared.AnimationFrame{}, false
	}
	motion, _ := monster.authoredAttackMotion()
	return motion.Frames[animation.frame], true
}

func (world *partyDungeonWorld) advanceMonsterAnimations(now time.Time) {
	for ref, actor := range world.actors {
		monster := actor.monster
		if monster == nil {
			continue
		}
		animation := partyMonsterAnimation{}
		if !actor.dead {
			animation = monster.predictAnimation(now)
		}
		previous := monster.animation
		monster.animation = animation
		if !partyDebugEnabled() || animation == previous || !animation.known {
			continue
		}
		frame, _ := monster.predictedFrame()
		attacks := 0
		for _, box := range frame.Boxes {
			if box.Kind == 15 {
				attacks++
			}
		}
		foundationlog.Robotf("[PARTY_MONSTER_FRAME] ref=%x definition=%d frame=%d elapsed_ms=%d start_ms=%d end_ms=%d base_rate=%g attack_boxes=%d finished=%t predicted=true\n",
			ref, monster.mobIndex, animation.frame, now.Sub(monster.stateAt).Milliseconds(), animation.startMS, animation.endMS, animation.rate, attacks, animation.finished)
	}
}
