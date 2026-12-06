package dnf

import (
	"encoding/binary"
	"testing"
	"time"
)

// Native START_MAP from Lorien with individual map movement enabled. The
// entering seat follows the monster, item and ridable tables at byte 112.
const individualRoomBody = "0100004b190f630000010c0006000000000000b4bc0100000001000000000001000000b5bc0100000001000000000002000000b6bc0100000001000000000003000000b7bc0100000001000000000004000000b8bc0100000001000000000005000000b9bc010000000100000000000000ad4bb9700000000000000000000000"

func TestIndividualRoomRequiresOwnMoveBeforeLoading(t *testing.T) {
	r := NewRobotVo(nil)
	conn := &captureSessionConn{}
	r.State, r.Conn, r.Cipher = StateRun, conn, newPartyTestCipher(t)
	r.partySelfPeer = partyIPPeer{uniqueID: 2, slot: 1, slotKnown: true}
	r.partyPeers[0] = partyIPPeer{uniqueID: 1, slot: 0, slotKnown: true}
	r.markPartyDungeonEnteredUnsafe(time.Now())
	r.partyDungeonLoading = false
	r.partyDungeonWorld.room, r.partyDungeonWorld.roomKnown = [2]byte{0, 0}, true
	r.partyDungeonWorld.actors = map[[4]byte]partyDungeonActor{
		partyDungeonPlayerReference(2): {position: partyDungeonPosition{x: 980, y: 220, known: 7}},
	}
	body := mustPartyHex(t, individualRoomBody)
	packet := makeEncryptedPartyRecvPacket(t, r.Cipher, 29, body)
	r.parsePacket(packet)
	if !r.partyDungeonMovePending || r.partyDungeonWorld.room != [2]byte{0, 0} {
		t.Fatal("another member's broadcast moved the local room")
	}
	if len(conn.written) != 61 || binary.LittleEndian.Uint16(conn.written[1:3]) != 48 {
		t.Fatalf("expected own MOVE_MAP, got %x", conn.written)
	}
	move, err := r.Cipher.Decrypt(48, conn.written[13:])
	if err != nil || move[0] != 1 || move[1] != 0 ||
		binary.LittleEndian.Uint32(move[2:6]) != 980 || binary.LittleEndian.Uint32(move[6:10]) != 220 {
		t.Fatalf("wrong departing position: %x, %v", move, err)
	}
	r.parsePacket(packet)
	r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 30, make([]byte, 8)))
	if len(conn.written) != 61 || !r.partyDungeonMovePending || !r.partyDungeonLoading {
		t.Fatal("duplicate broadcast sent another request or acknowledged another member's load")
	}
	body[112] = 1
	r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 29, body))
	if r.partyDungeonMovePending || r.partyDungeonWorld.room != [2]byte{1, 0} ||
		len(conn.written) != 82 || binary.LittleEndian.Uint16(conn.written[62:64]) != 40 {
		t.Fatal("own room confirmation did not initialize and finish loading")
	}
	r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 30, make([]byte, 8)))
	if r.partyDungeonLoading {
		t.Fatal("own load remained pending")
	}
}

func TestRoomLoadingMemberReadsTablesAndClearedRooms(t *testing.T) {
	body := mustPartyHex(t, individualRoomBody)
	if seat, ok := roomLoadingMember(body); !ok || seat != 0 {
		t.Fatal("captured new room seat missing")
	}
	for _, seat := range []byte{0, 1, 2, 3, 0xff} {
		body := make([]byte, 12)
		body[11] = seat
		if got, ok := roomLoadingMember(body); !ok || got != seat || !validRoomLoadingInfo(body) {
			t.Fatalf("cleared room seat %d missing", seat)
		}
	}
	// One dropped item, the room flag, and one ridable precede the seat.
	body = append(body[:109], make([]byte, 36)...)
	body[109], body[127], body[144] = 1, 1, 3
	if seat, ok := roomLoadingMember(body); !ok || seat != 3 {
		t.Fatal("item or ridable bytes were interpreted as a seat")
	}
	if _, ok := roomLoadingMember(body[:144]); ok {
		t.Fatal("truncated tables accepted")
	}
}

func TestFirstRoomLoadsForEveryMemberEvenWithRetainedServerSeat(t *testing.T) {
	r := NewRobotVo(nil)
	conn := &captureSessionConn{}
	r.State, r.Conn, r.Cipher = StateRun, conn, newPartyTestCipher(t)
	r.partySelfPeer = partyIPPeer{uniqueID: 2, slot: 1, slotKnown: true}
	r.partyPeers[0] = partyIPPeer{uniqueID: 1, slot: 0, slotKnown: true}
	r.markPartyDungeonEnteredUnsafe(time.Now())
	r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 29, mustPartyHex(t, individualRoomBody)))
	if !r.partyDungeonWorld.roomKnown || len(conn.written) != 21 || binary.LittleEndian.Uint16(conn.written[1:3]) != 40 {
		t.Fatal("initial room did not finish loading")
	}
}
