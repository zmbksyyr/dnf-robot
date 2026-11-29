package dnf

import (
	"testing"
	"time"
)

func TestDeadPartyActorStopsQueuedSkillRecoveryAndProjectiles(t *testing.T) {
	now := time.Unix(100, 0)
	unique := uint16(413)
	self := partyDungeonPlayerReference(unique)
	r := &RobotVo{
		partyDungeonEnteredAt:  now,
		partyDungeonLastAt:     now,
		partySelfPeer:          partyIPPeer{uniqueID: unique, slot: 1, slotKnown: true},
		partySkillRecoverAt:    now.Add(-time.Second),
		partySkillNextAt:       now.Add(time.Second),
		partyBasicAttackStep:   2,
		partyBasicAttackTarget: [4]byte{0x11, 2, 1, 2},
		partyBasicProjectiles:  []partyBasicProjectile{{created: true}},
		partyDungeonWorld: partyDungeonWorld{actors: map[[4]byte]partyDungeonActor{
			self: {dead: true, hp: 0, hpKnown: true},
		}},
	}
	r.flushPartyDungeonSkillUnsafe(nil, now)
	if len(r.partyBasicProjectiles) != 0 || !r.partySkillRecoverAt.IsZero() || !r.partySkillNextAt.IsZero() || r.partyBasicAttackStep != 0 || r.partyBasicAttackTarget != [4]byte{} {
		t.Fatalf("dead actor retained queued combat work: projectiles=%d recover=%s next=%s step=%d target=%x", len(r.partyBasicProjectiles), r.partySkillRecoverAt, r.partySkillNextAt, r.partyBasicAttackStep, r.partyBasicAttackTarget)
	}
}
