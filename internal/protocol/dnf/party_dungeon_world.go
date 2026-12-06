package dnf

import (
	"bytes"
	"encoding/binary"
	"math"
	"time"

	foundationlog "robot/internal/foundation/log"
	"robot/internal/shared"
)

type partyDungeonActor struct {
	monster        *partyDungeonMonsterState
	position       partyDungeonPosition
	direction      byte
	directionKnown bool
	standing       bool
	room           [2]byte
	seenAt         time.Time
	hp             int32
	hpKnown        bool
	mp             int32
	mpKnown        bool
	lastSkill      byte
	skillLevel     byte
	lastSkillAt    time.Time
	controller     uint16
	attackTarget   [4]byte
	lastHitFrom    [4]byte
	lastHitAt      time.Time
	dead           bool
	team           uint16
	teamKnown      bool
	objective      bool
	lastDamageAt   time.Time
	lastAttackAt   time.Time
}

type partyDungeonMonsterState struct {
	roomMonster
	definition        shared.MonsterDefinition
	definitionKnown   bool
	authoredCombat    shared.MonsterCombatStats
	combatKnown       bool
	state             byte
	stateData         []byte
	stateAt           time.Time
	animation         partyMonsterAnimation
	simulatedHitAt    time.Time
	simulatedAttackAt time.Time
}

type partyDungeonWorld struct {
	actors         map[[4]byte]partyDungeonActor
	contacts       []partyMonsterContact
	hitRecoverAt   time.Time
	entryFrom      [2]byte
	entryFromKnown bool
	room           [2]byte
	roomKnown      bool
	visited        map[[2]byte]bool
	lastArrival    map[byte]uint32
	nextLeader     partyDungeonActor
	target         [4]byte
	targetAttackAt time.Time
	navigation     partyDungeonNavigation
	objectives     []shared.DungeonObject
}

// The leader can walk back into a previously loaded room without another
// START_MAP. The real client pairs its own arrival and full position in a
// reliable frame. Ordinary movement may still be arriving from the old room.
func (r *RobotVo) observePartyRoomArrivalUnsafe(frame []byte, peer partyIPPeer, route byte, now time.Time) {
	world := &r.partyDungeonWorld
	if r.partyDungeonIndividual || !world.roomKnown || frame[0] != 1 || len(frame) < 24 || binary.LittleEndian.Uint16(frame[9:11]) != 11 || frame[12] != 79 {
		return
	}
	leader := partyDungeonPlayerReference(peer.uniqueID)
	if !bytes.Equal(frame[11:22], buildPartyActorRecord(1, 79, leader[:])) {
		return
	}
	size := int(binary.LittleEndian.Uint16(frame[22:24]))
	if size > len(frame)-24 {
		return
	}
	entries, ok := decodePartyDungeonMotion(frame[24 : 24+size])
	if !ok || len(entries) != 1 || entries[0].entity != leader || entries[0].controller != leader ||
		(partyDungeonPosition{}).apply(entries[0]).known&3 != 3 {
		return
	}
	seq := binary.LittleEndian.Uint32(frame[1:5])
	if last, seen := world.lastArrival[route]; seen && int32(seq-last) <= 0 {
		return
	}
	if world.lastArrival == nil {
		world.lastArrival = make(map[byte]uint32)
	}
	world.lastArrival[route] = seq
	room := [2]byte(entries[0].flags[:2])
	if room == world.room || !world.visited[room] || r.partyDungeonLoading {
		return
	}
	r.markPartyDungeonEnteredUnsafe(now)
	world.room, world.roomKnown = room, true
	r.partyDungeonLoading = false
}

func (world *partyDungeonWorld) loadRoomMonsters(body []byte) int {
	monsters := parseRoomMonsters(body)
	for _, monster := range monsters {
		if world.actors == nil {
			world.actors = make(map[[4]byte]partyDungeonActor)
		}
		ref := [4]byte{0x11, 2}
		binary.LittleEndian.PutUint16(ref[2:], monster.instID)
		actor := world.actors[ref]
		definition, known := shared.MonsterDefinitionForID(monster.mobIndex)
		actor.monster = &partyDungeonMonsterState{roomMonster: monster, definition: definition, definitionKnown: known}
		if known && !monster.champion {
			actor.monster.authoredCombat, actor.monster.combatKnown = definition.AuthoredCombatStats(int(monster.level))
		}
		if partyDebugEnabled() {
			stats := actor.monster.authoredCombat
			foundationlog.Robotf("[PARTY_MONSTER_COMBAT] ref=%x definition=%d level=%d champion=%t authored_known=%t strength=%d intelligence=%d physical_attack=%d physical_defense=%d magical_attack=%d magical_defense=%d\n", ref, monster.mobIndex, monster.level, monster.champion, actor.monster.combatKnown, stats.Strength, stats.Intelligence, stats.PhysicalAttack, stats.PhysicalDefense, stats.MagicalAttack, stats.MagicalDefense)
		}
		world.actors[ref] = actor
	}
	return len(monsters)
}

func partyDungeonPlayerReference(unique uint16) (ref [4]byte) {
	ref[0], ref[1] = 0x11, 1
	binary.LittleEndian.PutUint16(ref[2:], unique)
	return
}

func partyDungeonMonster(ref [4]byte) bool {
	return ref[0] == 0x11 && ref[1] == 2
}

func partyDungeonMapObject(ref [4]byte) bool {
	return ref[0] == 0x21 && ref[1] == 0
}

func (world *partyDungeonWorld) mapObjective(position partyDungeonPosition) bool {
	if position.known != 7 {
		return false
	}
	for _, object := range world.objectives {
		if position.x == float32(object.X) && position.y == float32(object.Y) && position.z == float32(object.Z) {
			return true
		}
	}
	return false
}

func (r *RobotVo) observePartyDungeonFrameUnsafe(frame []byte, peer partyIPPeer, now time.Time) {
	if !r.shouldFollowPartyPeerUnsafe(peer) || r.partyDungeonEnteredAt.IsZero() && !partyDebugEnabled() {
		return
	}
	// Walk the bodies in place: this runs for every party frame and the slice of
	// bodies was pure per-frame garbage.
	if len(frame) < 9 || len(frame) != 9+int(binary.LittleEndian.Uint16(frame[5:7])) {
		return
	}
	payload := frame[9:]
	if frame[0] == 2 {
		r.observePartyDungeonBodyUnsafe(payload, peer.accID, now)
		return
	}
	if frame[0] != 1 {
		return
	}
	for len(payload) >= 2 {
		size := int(binary.LittleEndian.Uint16(payload))
		payload = payload[2:]
		if size == 0 || size > len(payload) {
			return
		}
		r.observePartyDungeonBodyUnsafe(payload[:size], peer.accID, now)
		payload = payload[size:]
	}
}

func (r *RobotVo) observePartyDungeonBodyUnsafe(body []byte, peer uint32, now time.Time) {
	r.recordPartyDungeonBodyUnsafe(peer, "RX", body)
	// Preparation messages matter to loading diagnostics, but actor/resource
	// state belongs to a room confirmed by the server.
	if r.partyDungeonEnteredAt.IsZero() {
		return
	}
	r.observePartyProjectileHitUnsafe(body, now)
	r.partyDungeonWorld.observeFromLeader(body, now, partyDungeonPlayerReference(r.partyPeerForSlotUnsafe(0).uniqueID))
	r.rememberPartyResourcesUnsafe()
}

func (world *partyDungeonWorld) observe(body []byte, now time.Time) {
	world.observeFromLeader(body, now, [4]byte{})
}

func (world *partyDungeonWorld) observeFromLeader(body []byte, now time.Time, leader [4]byte) {
	if entries, ok := decodePartyDungeonMotion(body); ok {
		if world.actors == nil {
			world.actors = make(map[[4]byte]partyDungeonActor)
		}
		for _, entry := range entries {
			if !partyDungeonMapObject(entry.entity) && (entry.entity[0] != 0x11 || (entry.entity[1] != 1 && entry.entity[1] != 2)) {
				continue
			}
			actor := world.actors[entry.entity]
			room := [2]byte{entry.flags[0], entry.flags[1]}
			if world.roomKnown && room != world.room {
				// The leader's next room can arrive over UDP before START_MAP.
				// Keep its position apart from the active room's actors.
				if entry.entity == leader {
					pending := &world.nextLeader
					if pending.room != room {
						*pending = partyDungeonActor{room: room}
					}
					pending.position = pending.position.apply(entry)
					pending.seenAt = now
				}
				continue
			}
			if !actor.seenAt.IsZero() && actor.room != room {
				// Retain fields belong to one room's coordinate system. A late
				// delta from another room cannot inherit this room's coordinates.
				actor.position = partyDungeonPosition{}
			}
			position := actor.position.apply(entry)
			if actor.position != position {
				actor.standing = false
			}
			actor.position = position
			actor.direction, actor.directionKnown = (entry.flags[2]>>5)&1, true
			actor.room = room
			actor.objective = actor.objective || partyDungeonMapObject(entry.entity) && world.mapObjective(actor.position)
			actor.seenAt = now
			world.actors[entry.entity] = actor
		}
		return
	}
	if len(body) < 11 || (body[0] != 1 && body[0] != 2) {
		return
	}
	command := binary.LittleEndian.Uint16(body[1:3])
	if command == partyDungeonEnvelopeCommand {
		if inner, payload, ok := decodePartyDungeonEnvelope(body); ok {
			world.observeActorEvent(inner, payload, now)
		}
		return
	}
	if !partyDungeonActorEvent(command) {
		return
	}
	payload := make([]byte, len(body)-7)
	for i, value := range body[7:] {
		payload[i] = value ^ 0x7e
	}
	checksum := partyPayloadChecksum(payload)
	if body[3] != checksum[0] || body[0] == 1 && string(body[3:7]) != string(checksum[:]) {
		return
	}
	world.observeActorEvent(command, payload, now)
}

func (world *partyDungeonWorld) observeActorEvent(command uint16, payload []byte, now time.Time) {
	if !validPartyDungeonActorEvent(command, len(payload)) {
		return
	}
	var ref [4]byte
	copy(ref[:], payload)
	if command == 19 || command == 20 {
		// HIT_OBJECT and HP_DAMAGE identify attacker first, then victim. Current
		// HP follows a float, five shorts and two damage-related integers.
		// Read the peer's resulting HP; do not subtract the reported damage.
		copy(ref[:], payload[4:8])
	}
	if !partyDungeonMapObject(ref) && (ref[0] != 0x11 || (ref[1] != 1 && ref[1] != 2)) {
		return
	}
	if world.actors == nil {
		world.actors = make(map[[4]byte]partyDungeonActor)
	}
	actor := world.actors[ref]
	actor.seenAt = now
	switch command {
	case 5:
		if len(payload) != 9+int(binary.LittleEndian.Uint16(payload[5:7])) {
			return
		}
		actor.standing = payload[4] == 0
		if actor.monster != nil {
			monster := actor.monster
			monster.state, monster.stateAt = payload[4], now
			monster.animation = partyMonsterAnimation{}
			monster.stateData = append(monster.stateData[:0], payload[7:len(payload)-2]...)
			if partyDebugEnabled() && monster.state == 8 {
				motion, known := monster.authoredAttackMotion()
				foundationlog.Robotf("[PARTY_MONSTER_ATTACK] ref=%x definition=%d level=%d state_data=%x definition_known=%t animation=%s frames=%d authored_animation_known=%t\n",
					ref, monster.mobIndex, monster.level, monster.stateData, monster.definitionKnown, motion.Animation, len(motion.Frames), known)
			}
		}
	case 6:
		actor.controller = binary.LittleEndian.Uint16(payload[4:])
	case 13, 25:
		offset := 4
		if command == 25 {
			offset = 6
			actor.lastSkill, actor.skillLevel, actor.lastSkillAt = payload[4], payload[5], now
		}
		mp, ok := partyDungeonMPValue(payload[offset:])
		if !ok {
			return
		}
		actor.mp, actor.mpKnown = mp, true
	case 19:
		copy(actor.lastHitFrom[:], payload[:4])
		actor.lastHitAt = now
	case 32:
		copy(actor.attackTarget[:], payload[4:8])
	case 12, 20:
		hpOffset := 4
		if command == 20 {
			hpOffset = 30
		}
		hp, ok := partyDungeonHPValue(payload[hpOffset:])
		if !ok {
			return
		}
		if !actor.hpKnown || hp < actor.hp {
			actor.lastDamageAt = now
		}
		actor.hp = hp
		actor.hpKnown = true
		actor.dead = actor.hp <= 0 || (partyDungeonMonster(ref) || actor.objective) && actor.dead
	case 23:
		actor.dead = true
	case 54:
		// Original SET_TEAM reads group, unique and team as three words,
		// then calls virtual+0x228. Its getter (+0x22c) feeds the ordinary
		// relation comparison in sq_FindEnemyTarget's 0x872c60 predicate.
		actor.team = binary.LittleEndian.Uint16(payload[4:])
		actor.teamKnown = true
	}
	world.actors[ref] = actor
	if actor.dead && world.target == ref {
		world.target = [4]byte{}
		world.targetAttackAt = time.Time{}
	}
}

// This resolves the ordinary state-8 request's authored input only. Scripts,
// speed modifiers and native state transitions can change the runtime motion.
func (monster *partyDungeonMonsterState) authoredAttackMotion() (shared.MonsterMotion, bool) {
	if !monster.definitionKnown || monster.state != 8 || len(monster.stateData) != 1 || int(monster.stateData[0]) >= len(monster.definition.Motions) {
		return shared.MonsterMotion{}, false
	}
	motion := monster.definition.Motions[monster.stateData[0]]
	return motion, motion.Known
}

// HP is a signed native field: SET_HP may carry a negative death sentinel in
// captures from the original client. Preserve that representation; only MP is
// rejected when its uint32 encoding would wrap into a negative value.
func partyDungeonHPValue(data []byte) (int32, bool) {
	if len(data) < 4 {
		return 0, false
	}
	return int32(binary.LittleEndian.Uint32(data[:4])), true
}

func partyDungeonMPValue(data []byte) (int32, bool) {
	if len(data) < 4 {
		return 0, false
	}
	value := binary.LittleEndian.Uint32(data[:4])
	if value > math.MaxInt32 {
		return 0, false
	}
	return int32(value), true
}

func (world *partyDungeonWorld) playerCanAct(unique uint16) bool {
	actor := world.actors[partyDungeonPlayerReference(unique)]
	return !actor.dead
}

func partyDungeonActorEvent(command uint16) bool {
	switch command {
	case 5, 6, 12, 13, 19, 20, 23, 25, 32, 54:
		return true
	}
	return false
}

func validPartyDungeonActorEvent(command uint16, size int) bool {
	switch command {
	case 5:
		return size >= 9
	case 6, 54:
		return size == 6
	case 12:
		return size == 16
	case 13, 32:
		return size == 8
	case 19:
		// The original sender has 25 bytes; its wire protection adds four.
		return size == 29
	case 20:
		return size == 44
	case 23:
		return size == 4
	case 25:
		return size == 11
	}
	return false
}

func (world *partyDungeonWorld) targetable(self, ref [4]byte, actor partyDungeonActor) bool {
	if !(partyDungeonMonster(ref) || actor.objective) || actor.dead || actor.position.known&3 != 3 {
		return false
	}
	// This is a same-team exclusion, not the complete native enemy predicate:
	// native status effects can override relations and are not observed here.
	// Only compare received teams; kind and party slot do not establish a team.
	// Authored map objectives retain their separate selection rules.
	owner := world.actors[self]
	// Native sq_FindEnemyTarget traverses the owner's current scene vector
	// (virtual+0x64, then scene+0xb0/+0xb4). A delayed motion record can put
	// another room's actors back into our protocol view after a room reset.
	// Compare the received room grid whenever the owner's position is known;
	// (0,0) is a valid room, not an unknown sentinel.
	if owner.position.known&3 == 3 && owner.room != actor.room {
		return false
	}
	return !partyDungeonMonster(ref) || !owner.teamKnown || !actor.teamKnown || owner.team != actor.team
}

// combatRoom keeps an attack in the owner's observed coordinate system. Peer
// motion can announce a different room before the server's loading/reset packet;
// wait for the transition instead of stamping old coordinates with the peer room.
func (world *partyDungeonWorld) combatRoom(self, leader [4]byte) ([2]byte, bool) {
	owner := world.actors[self]
	peer := world.actors[leader]
	if world.roomKnown && (owner.room != world.room || peer.room != world.room || peer.position.known&3 != 3) {
		return [2]byte{}, false
	}
	if owner.position.known&3 != 3 || peer.position.known&3 == 3 && peer.room != owner.room {
		return [2]byte{}, false
	}
	return owner.room, true
}

func (world *partyDungeonWorld) nearestTarget(self [4]byte, position partyDungeonPosition) ([4]byte, partyDungeonPosition, bool) {
	if position.known&3 != 3 {
		return [4]byte{}, partyDungeonPosition{}, false
	}
	// Motion is a delta stream, not an actor heartbeat: a living monster can
	// go several seconds without an update. Keep it until a death/destroy or
	// room reset; timing out its last position made the Robot abandon enemies.
	// Keep the chosen target while approaching instead of crossing between them.
	if actor, ok := world.actors[world.target]; ok && world.targetable(self, world.target, actor) {
		return world.target, actor.position, true
	}
	var selected [4]byte
	var point partyDungeonPosition
	best := math.Inf(1)
	for ref, actor := range world.actors {
		if !world.targetable(self, ref, actor) {
			continue
		}
		distance := math.Hypot(float64(actor.position.x-position.x), 2*float64(actor.position.y-position.y))
		if distance < best || distance == best && binary.LittleEndian.Uint32(ref[:]) < binary.LittleEndian.Uint32(selected[:]) {
			selected, point, best = ref, actor.position, distance
		}
	}
	world.target = selected
	world.targetAttackAt = time.Time{}
	return selected, point, best < math.Inf(1)
}

// Record attempted attacks only after their frame was sent. Motion silence is
// not evidence of death or failed combat, and approaching a target is not an
// attack attempt.
func (world *partyDungeonWorld) noteTargetAttack(ref [4]byte, now time.Time) {
	if ref != world.target {
		return
	}
	actor, ok := world.actors[ref]
	if !ok || actor.dead {
		return
	}
	actor.lastAttackAt = now
	world.actors[ref] = actor
	if world.targetAttackAt.IsZero() {
		world.targetAttackAt = now
	}
}

// Give other observed enemies a turn after sustained attacks without an HP
// decrease. Keep every actor and its HP: this changes combat priority only.
// Prefer the least recently attacked alternative so several unresponsive
// targets cannot continually hide the remaining enemies.
func (world *partyDungeonWorld) reconsiderTarget(self [4]byte, position partyDungeonPosition, now time.Time) {
	const progressTimeout = 15 * time.Second
	if position.known&3 != 3 || world.targetAttackAt.IsZero() {
		return
	}
	current := world.actors[world.target]
	progressAt := world.targetAttackAt
	if current.lastDamageAt.After(progressAt) {
		progressAt = current.lastDamageAt
	}
	if now.Sub(progressAt) < progressTimeout || now.Sub(current.lastAttackAt) > 3*time.Second {
		return
	}
	var selected [4]byte
	var lastAttackAt time.Time
	best := math.Inf(1)
	for ref, actor := range world.actors {
		if ref == world.target || !world.targetable(self, ref, actor) {
			continue
		}
		distance := math.Hypot(float64(actor.position.x-position.x), 2*float64(actor.position.y-position.y))
		if best == math.Inf(1) || actor.lastAttackAt.Before(lastAttackAt) || actor.lastAttackAt.Equal(lastAttackAt) &&
			(distance < best || distance == best && binary.LittleEndian.Uint32(ref[:]) < binary.LittleEndian.Uint32(selected[:])) {
			selected, lastAttackAt, best = ref, actor.lastAttackAt, distance
		}
	}
	if best < math.Inf(1) {
		world.target = selected
		world.targetAttackAt = time.Time{}
	}
}
