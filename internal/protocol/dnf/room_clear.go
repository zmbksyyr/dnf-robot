package dnf

import (
	"encoding/binary"
)

// Like party and town notifications, START_MAP can arrive with a plain body
// outside the anti envelope. Validate both existing receive forms before
// acknowledging the room; plaintext need not have an encrypted block length.
func (r *RobotVo) selectRoomLoadingBodyUnsafe(packet robotInboundPacket) ([]byte, bool) {
	candidates, _ := recvBodyCandidates(r.Cipher, packet.data, packet.isAnti)
	var selected *recvBodyCandidate
	for i := range candidates {
		candidate := &candidates[i]
		if !validRoomLoadingInfo(candidate.body) {
			continue
		}
		if selected == nil || candidate.source == r.partyRecvSource {
			selected = candidate
		}
	}
	if selected == nil {
		return nil, false
	}
	r.rememberPartyRecvSourceUnsafe(selected.source)
	return selected.body, true
}

// roomMonster is one entry of the room information packet.
type roomMonster struct {
	instID   uint16
	mobIndex uint32
	level    byte
	champion bool
}

// A cleared START_MAP omits the new-room table. Byte 9 identifies that form;
// the empty variant has a zero ridable count and a seat byte at offsets 10/11.
// Its cipher padding must not be interpreted as a monster count.
func validRoomLoadingInfo(body []byte) bool {
	if hasClearedRoomPrefix(body) {
		_, ok := roomLoadingMember(body)
		return ok
	}
	return validRoomMonsterTable(body)
}

func hasClearedRoomPrefix(body []byte) bool {
	return len(body) >= 12 && body[9] == 0
}

// START_MAP ends with the entering seat, or 0xff for a party-wide load.
// The prefix differs for cleared rooms. New rooms carry monster and dropped
// item tables, then a room flag. Both forms carry 16-byte ridable entries.
// Cipher padding follows the seat and must not be interpreted as room data.
func roomLoadingMember(body []byte) (byte, bool) {
	if len(body) < 12 {
		return 0, false
	}
	offset := 10
	if !hasClearedRoomPrefix(body) {
		if !validRoomMonsterTable(body) {
			return 0, false
		}
		offset = 13 + int(body[12])*16
		if offset >= len(body) {
			return 0, false
		}
		offset += 1 + int(body[offset])*16 + 1
	}
	if offset >= len(body) {
		return 0, false
	}
	offset += 1 + int(body[offset])*16
	if offset >= len(body) || body[offset] >= 4 && body[offset] != 0xff {
		return 0, false
	}
	if size := offset + 1; len(body) != size && len(body) != alignTo(size+4, 16) {
		return 0, false
	}
	return body[offset], true
}

// START_MAP writes a random seed at offset 3. Only a new-room body includes
// the PVF map index: a short at offset 10, immediately before the monster count.
// The cleared-room variant omits it, so it must not select another map's objects.
func roomMapID(body []byte) (uint32, bool) {
	if hasClearedRoomPrefix(body) || !validRoomMonsterTable(body) {
		return 0, false
	}
	return uint32(binary.LittleEndian.Uint16(body[10:12])), true
}

// parseRoomMonsters reads the monster table out of a room information body.
//
// CBattle_Field::MakePacket(29), 0x8309368..0x8309442, writes each entry as
// short/int/short/int/byte/byte/byte/byte. In particular the PVF data index is
// four bytes; the following level is not part of that index.
func validRoomMonsterTable(body []byte) bool {
	return len(body) >= 13 && 13+int(body[12])*16 <= len(body)
}

func parseRoomMonsters(body []byte) []roomMonster {
	if !validRoomMonsterTable(body) {
		return nil
	}
	count := int(body[12])
	const entrySize = 16
	if count == 0 {
		return nil
	}
	monsters := make([]roomMonster, 0, count)
	for i := 0; i < count; i++ {
		base := 13 + i*entrySize
		monsters = append(monsters, roomMonster{
			instID:   binary.LittleEndian.Uint16(body[base+6 : base+8]),
			mobIndex: binary.LittleEndian.Uint32(body[base+8 : base+12]),
			level:    body[base+12],
			champion: body[base+14] != 0,
		})
	}
	return monsters
}
