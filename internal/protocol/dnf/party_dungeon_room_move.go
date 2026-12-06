package dnf

import (
	"encoding/binary"
	"time"

	foundationlog "robot/internal/foundation/log"
)

// An individual-map START_MAP is broadcast to the party, including members
// still in the previous room. Each follower must request its own move before
// acknowledging loading or publishing a position in the destination.
func (r *RobotVo) followPartyRoomUnsafe(body []byte) {
	world := &r.partyDungeonWorld
	room := [2]byte{body[0], body[1]}
	if r.partyDungeonMovePending || r.partyDungeonLoading || !world.roomKnown || world.room == room ||
		!r.shouldFollowPartyPeerUnsafe(r.partyPeerForSlotUnsafe(0)) || !world.playerCanAct(r.partySelfPeer.uniqueID) {
		return
	}
	position := world.actors[partyDungeonPlayerReference(r.partySelfPeer.uniqueID)].position
	if position.known&3 != 3 {
		return
	}
	// MSG_MOVE_MAP is 43 bytes, padded to Kasumi's eight-byte block size.
	// After the destination and departing position,
	// the client carries fatigue and per-member combat telemetry. Robot has no
	// client trap bits or frame counters, so those fields remain zero.
	payload := make([]byte, alignTo(43, 8))
	copy(payload, room[:])
	binary.LittleEndian.PutUint32(payload[2:6], uint32(position.x))
	binary.LittleEndian.PutUint32(payload[6:10], uint32(position.y))
	packet, err := buildSendPacket(48, uint16(r.PacketID), payload, r.Cipher)
	if err != nil || !r.sendRaw(packet) {
		foundationlog.Robotf("[PARTY_ROOM_MOVE_ERROR] uid=%d room=(%d,%d) err=%v\n", r.UID, room[0], room[1], err)
		return
	}
	r.PacketID++
	r.partyDungeonMovePending, r.partyDungeonLoading = true, true
	r.cancelPartyDungeonReliableUnsafe(time.Now())
	foundationlog.Robotf("[PARTY_ROOM_MOVE] uid=%d from=(%d,%d) to=(%d,%d)\n", r.UID, world.room[0], world.room[1], room[0], room[1])
}
