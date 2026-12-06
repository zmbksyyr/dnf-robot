package dnf

import (
	"bytes"
	"math"
	"net"
	"testing"
	"time"
)

func TestPlacementAfterLeaderReturnsThroughClearedRoom(t *testing.T) {
	// The last START_MAP was (0,1). The leader returned through (0,0) and
	// entered (1,0) before the next observed START_MAP.
	r := NewRobotVo(nil)
	r.State, r.Cipher, r.Conn = StateRun, newPartyTestCipher(t), &captureSessionConn{}
	r.partySelfPeer = partyIPPeer{uniqueID: 2534, slot: 1, slotKnown: true}
	peer := partyIPPeer{uniqueID: 976, slot: 0, slotKnown: true}
	r.partyPeers[0] = peer
	sender, receiver := comboTestTransport(t, r)
	r.markPartyDungeonEnteredUnsafe(time.Now())
	r.partyDungeonWorld.room, r.partyDungeonWorld.roomKnown = [2]byte{0, 1}, true
	transition := mustPartyHex(t, "0105290000500000000b00014f00fe5dae946f7fae7d1e0001040059eb11ab7f6f7fae7d6f7fae7d7f7e4e2b2b3f7e7ed23c7e7e403d2100022200c7d5672c6f7cea0d7c7c6f7ceb0d7c7c6f7ce80d7c7c6f7ce90d7c7c8181")
	r.buildPartyTQOSRepliesUnsafe(transition, 1, peer)
	room := mustPartyHex(t, capturedRoomBody)
	room[0], room[1] = 1, 0
	r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 29, room))
	r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 30, make([]byte, 8)))
	r.flushPartyDungeonFollowUnsafe(sender, time.Now())
	buf := make([]byte, 1024)
	receiver.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	n, _, err := receiver.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("no placement after START_MAP: %v (%s)", err, r.partyDungeonWorld.navigation.reason)
	}
	bodies, ok := partyDungeonFrameBodies(buf[:n])
	if !ok || buf[0] != 1 || len(bodies) == 0 {
		t.Fatalf("missing reliable placement: %x", buf[:n])
	}
	motion, ok := decodePartyDungeonMotion(bodies[len(bodies)-1])
	if !ok || len(motion) != 1 || motion[0].entity != partyDungeonPlayerReference(2534) ||
		motion[0].flags[0] != 1 || motion[0].flags[1] != 0 {
		t.Fatalf("unexpected placement: %+v", motion)
	}
	pos := (partyDungeonPosition{}).apply(motion[0])
	if pos.x != 86 || pos.y != 190 {
		t.Fatalf("invented an entrance direction across nonadjacent rooms: %+v", pos)
	}
}

func TestClearedRoomReturnUsesLeadersReliableArrival(t *testing.T) {
	r := NewRobotVo(nil)
	r.State, r.Cipher, r.Conn = StateRun, newPartyTestCipher(t), &captureSessionConn{}
	r.partySelfPeer = partyIPPeer{uniqueID: 2534, slot: 1, slotKnown: true}
	peer := partyIPPeer{uniqueID: 976, slot: 0, slotKnown: true}
	r.partyPeers[0] = peer
	sender, receiver := comboTestTransport(t, r)
	for _, y := range []byte{0, 1} {
		body := mustPartyHex(t, capturedRoomBody)
		body[0], body[1] = 0, y
		r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 29, body))
		r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 30, make([]byte, 8)))
	}
	// The real leader returns through the north gate. A late position
	// without the leader's arrival must not change the active room.
	frame := mustPartyHex(t, "018d1b00002d0000000b00014f00fe5dae946f7fae7d1e0001040027ee86ec7f6f7fae7d6f7fae7d7e7e6e2b2b3f7efe663a7e7ed53d")
	bodies, ok := partyDungeonFrameBodies(frame)
	if !ok || len(bodies) != 2 {
		t.Fatal("invalid return capture")
	}
	r.buildPartyTQOSRepliesUnsafe(buildPartyUnreliablePacket(1, 0, 0, bodies[1]), 1, peer)
	if r.partyDungeonWorld.room != [2]byte{0, 1} {
		t.Fatal("late motion changed rooms")
	}
	r.buildPartyTQOSRepliesUnsafe(frame, 1, peer)
	r.flushPartyDungeonFollowUnsafe(sender, time.Now())
	if r.partyDungeonWorld.room != [2]byte{0, 0} || r.partyDungeonLoading {
		t.Fatalf("still in room %v after reliable return", r.partyDungeonWorld.room)
	}
	buf := make([]byte, 1024)
	receiver.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	n, _, err := receiver.ReadFromUDP(buf)
	if err != nil {
		t.Fatal(err)
	}
	bodies, ok = partyDungeonFrameBodies(buf[:n])
	if !ok || buf[0] != 1 || len(bodies) == 0 {
		t.Fatalf("missing reliable placement in previously visited room: %x", buf[:n])
	}
	entries, ok := decodePartyDungeonMotion(bodies[len(bodies)-1])
	if !ok || len(entries) != 1 || entries[0].entity != partyDungeonPlayerReference(2534) ||
		[2]byte(entries[0].flags[:2]) != [2]byte{0, 0} {
		t.Fatalf("wrong member or room after return: %+v", entries)
	}
	// A delayed reliable entry for the room just left is acknowledged
	// by the transport, but must not undo the leader's newer arrival.
	leaderRecords, _ := partyDungeonFrameBodies(frame)
	motion, _ := decodePartyDungeonMotion(leaderRecords[1])
	motion[0].flags[1] = 1
	leaderRecords[1], _ = buildPartyDungeonMotion(motion)
	r.buildPartyTQOSRepliesUnsafe(buildPartyReliablePacket(0x1b8c, 0, 0, leaderRecords), 1, peer)
	if r.partyDungeonWorld.room != [2]byte{0, 0} {
		t.Fatal("late reliable entry undid the return")
	}
	motion[0].flags[1] = 2
	leaderRecords[1], _ = buildPartyDungeonMotion(motion)
	r.buildPartyTQOSRepliesUnsafe(buildPartyReliablePacket(0x1b8e, 0, 0, leaderRecords), 1, peer)
	if r.partyDungeonWorld.room != [2]byte{0, 0} {
		t.Fatal("entered an unexplored room before START_MAP")
	}
}

func TestStartMapPreservesEarlyLeaderPositionAndDiscardsOldRoomMotion(t *testing.T) {
	r := NewRobotVo(nil)
	r.State, r.Cipher, r.Conn = StateRun, newPartyTestCipher(t), &captureSessionConn{}
	r.partySelfPeer = partyIPPeer{uniqueID: 1, slot: 1, slotKnown: true}
	peer := partyIPPeer{uniqueID: 2, slot: 0, slotKnown: true}
	r.partyPeers[0] = peer
	sender, receiver := comboTestTransport(t, r)
	self, leader := partyDungeonPlayerReference(1), partyDungeonPlayerReference(2)
	first, next := [2]byte{1, 1}, [2]byte{1, 2}
	startMap := func(room [2]byte) {
		body := mustPartyHex(t, capturedRoomBody)
		copy(body[:2], room[:])
		r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 29, body))
	}
	motion := func(entity [4]byte, room [2]byte, sequence uint32, x, y float32, reliable bool, retainAxis ...int) {
		entry := partyDungeonMotion{entity: entity, controller: entity, modes: 0x415555, flags: [3]byte{room[0], room[1], 0x10}}
		entry.values[9], entry.values[10] = math.Float32bits(x), math.Float32bits(y)
		for _, axis := range retainAxis {
			entry.modes |= 2 << (2 * (9 + axis))
		}
		body, ok := buildPartyDungeonMotion([]partyDungeonMotion{entry})
		if !ok {
			t.Fatal("could not build player motion")
		}
		if reliable {
			r.buildPartyTQOSRepliesUnsafe(buildPartyReliablePacket(sequence, 0, 0, [][]byte{body}), 1, peer)
		} else {
			r.buildPartyTQOSRepliesUnsafe(buildPartyUnreliablePacket(sequence, 0, 0, body), 1, peer)
		}
	}
	r.markPartyDungeonEnteredUnsafe(time.Now())
	motion(leader, first, 0, 408, 299, false)
	startMap(first)
	if pos := r.partyDungeonWorld.actors[leader].position; pos.known&3 != 3 || pos.x != 408 || pos.y != 299 {
		t.Fatalf("first room lost early leader position: %+v", pos)
	}
	motion(self, first, 1, 415, 300, false)
	motion(leader, first, 2, 410, 300, false)
	// The leader's reliable room position may be ACKed before the game TCP
	// notification. Old-room UDP can still arrive on either side of it.
	motion(leader, next, 8, 410, 0, true, 1)
	motion(leader, next, 9, 0, 185, true, 0)
	motion(leader, first, 3, 410, 305, false)
	startMap(next)
	motion(leader, first, 4, 410, 306, false)
	motion(self, first, 5, 415, 306, false)
	r.parsePacket(makeEncryptedPartyRecvPacket(t, r.Cipher, 30, make([]byte, 8)))
	now := time.Now()
	r.flushPartyDungeonFollowUnsafe(sender, now)

	buf := make([]byte, 1024)
	receiver.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	n, _, err := receiver.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("missing placement in server-confirmed room: %v", err)
	}
	bodies, ok := partyDungeonFrameBodies(buf[:n])
	if !ok || buf[0] != 1 || len(bodies) != 1 {
		t.Fatalf("expected one reliable placement record, got %x", buf[:n])
	}
	entries, ok := decodePartyDungeonMotion(bodies[0])
	if !ok || len(entries) != 1 {
		t.Fatalf("invalid placement: %+v", entries)
	}
	entry := entries[0]
	position := (partyDungeonPosition{}).apply(entry)
	if entry.entity != self || [2]byte{entry.flags[0], entry.flags[1]} != next || position.x != 410 || position.y != 265 {
		t.Fatalf("wrong room or stale coordinates in placement: %+v %+v", entry, position)
	}
	firstFrame := bytes.Clone(buf[:n])
	r.flushPartyReliableUnsafe(sender, now.Add(partyReliableRetryInitial))
	n, _, err = receiver.ReadFromUDP(buf)
	if err != nil || !bytes.Equal(buf[:n], firstFrame) {
		t.Fatalf("unacknowledged placement did not retry unchanged: %x, %v", buf[:n], err)
	}
}

func TestRoomEntryDoesNotReplayOldDeltaOrStandInReturnGate(t *testing.T) {
	// Windows 2026-11-22 18:11:33: an old-room unreliable delta arrived
	// during loading, followed by a reliable full position in the new room.
	// Replaying either the old delta or the exact entrance caused a return.
	now := time.Unix(100, 0)
	r := &RobotVo{UID: 17000015,
		partySelfPeer:         partyIPPeer{uniqueID: 1, slot: 1, slotKnown: true},
		partyDungeonEnteredAt: now, partyDungeonLastAt: now,
	}
	r.partyPeers[0] = partyIPPeer{uniqueID: 2, slot: 0, slotKnown: true}
	peer := r.partyPeers[0]
	r.partyDungeonWorld.observe(mustPartyHex(t, "0104002e323dc77f6f7f7f7e6f7f7f7e7f7d6e2b2b3f16f9d13d096b683d"), now)
	r.partyDungeonWorld.observe(mustPartyHex(t, "010400a26240e07f6f7f7c7e6f7f7c7e7f7d6e2b2b3fcd4b033d7e7e6b3d"), now)
	r.markPartyDungeonEnteredUnsafe(now.Add(10 * time.Millisecond))
	sender, receiver := comboTestTransport(t, r)
	old := mustPartyHex(t, "02c60300001e000000010400728156e07f6f7f7c7e6f7f7c7e7f7d7e2b6b37b4e46a3d71d3bbbc")
	fresh := mustPartyHex(t, "01f75b00002d0000000b00014f00280bcff16f7f7c7e1e00010400361b6f8f7f6f7f7c7e6f7f7c7e7f7c6e2b2b3f7efe313a7e7ed43d")
	for i, frame := range [][]byte{old, fresh} {
		at := now.Add(time.Duration(46+i*554) * time.Millisecond)
		r.observePartyDungeonFrameUnsafe(frame, peer, at)
		if !r.queuePartyDungeonFollowUnsafe(frame, peer, at) {
			t.Fatal("captured motion not queued")
		}
		if i == 0 {
			// A complete old-room update must not bootstrap the new room either.
			r.partyDungeonWorld.observe(mustPartyHex(t, "010400a26240e07f6f7f7c7e6f7f7c7e7f7d6e2b2b3fcd4b033d7e7e6b3d"), at)
			r.partyDungeonLoading = false
			r.flushPartyDungeonFollowUnsafe(sender, now.Add(500*time.Millisecond))
			receiver.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
			if _, _, err := receiver.ReadFromUDP(make([]byte, 1024)); err == nil {
				t.Fatal("old room motion was replayed after loading")
			} else if e, ok := err.(net.Error); !ok || !e.Timeout() {
				t.Fatal(err)
			}
		}
	}
	r.flushPartyDungeonFollowUnsafe(sender, now.Add(time.Second))
	receiver.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 1024)
	n, _, err := receiver.ReadFromUDP(buf)
	if err != nil {
		t.Fatal(err)
	}
	frames, ok := partyDungeonFrameBodies(buf[:n])
	if !ok || len(frames) != 1 {
		t.Fatalf("entry frame: %x", buf[:n])
	}
	entries, ok := decodePartyDungeonMotion(frames[0])
	if !ok || len(entries) != 1 {
		t.Fatal("entry motion missing")
	}
	entry := entries[0]
	position := (partyDungeonPosition{}).apply(entry)
	if entry.entity != partyDungeonPlayerReference(1) || entry.controller != entry.entity || entry.flags[0] != 1 || entry.flags[1] != 2 || position.x != 830 || position.y != 260 || position.known != 7 {
		t.Fatalf("entry did not stage inside the new room: %+v %+v", entry, position)
	}
	if len(r.partyDungeonFollow) != 0 {
		t.Fatal("entry left stale leader replay queued")
	}
}

func TestRoomEntryStagesInwardInEachDirectionAndWaitsForLoading(t *testing.T) {
	for _, tc := range []struct {
		name         string
		room         [2]byte
		x, y         float32
		wantX, wantY float32
	}{
		{"up", [2]byte{1, 0}, 830, 340, 830, 260},
		{"down", [2]byte{1, 2}, 830, 150, 830, 230},
		{"left", [2]byte{0, 1}, 1500, 240, 1420, 240},
		{"right", [2]byte{2, 1}, 50, 240, 130, 240},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Unix(100, 0)
			world, self, leader, enemy := navigationTestWorld(now)
			delete(world.actors, enemy)
			actor := world.actors[self]
			actor.room = [2]byte{1, 1}
			world.actors[self] = actor
			actor = world.actors[leader]
			actor.room, actor.position.x, actor.position.y = tc.room, tc.x, tc.y
			world.actors[leader] = actor
			// New-room UDP can beat the server notification. It must not
			// relabel the old position or start chasing in that room yet.
			if _, move, active := world.planNavigation(self, leader, now, 70); move || !active {
				t.Fatal("peer room changed before server loading")
			}
			r := &RobotVo{partyDungeonWorld: world, partySelfPeer: partyIPPeer{uniqueID: 5}}
			r.markPartyDungeonEnteredUnsafe(now)
			// START_GAME and START_MAP may both reset an empty world.
			r.markPartyDungeonEnteredUnsafe(now)
			r.partyDungeonWorld.actors = map[[4]byte]partyDungeonActor{leader: actor}
			position, move, active := r.partyDungeonWorld.planNavigation(self, leader, now, 70)
			if !move || !active || position.x != tc.wantX || position.y != tc.wantY || position.known != 7 {
				t.Fatalf("did not initialize inside %s entrance: %+v", tc.name, position)
			}
		})
	}
}

func TestRoomMotionDoesNotRetainCoordinatesAcrossRoomBoundary(t *testing.T) {
	now := time.Unix(100, 0)
	world := partyDungeonWorld{}
	world.observe(mustPartyHex(t, "010400361b6f8f7f6f7f7c7e6f7f7c7e7f7c6e2b2b3f7efe313a7e7ed43d"), now)
	world.observe(mustPartyHex(t, "010400728156e07f6f7f7c7e6f7f7c7e7f7d7e2b6b37b4e46a3d71d3bbbc"), now.Add(time.Millisecond))
	position := world.actors[partyDungeonPlayerReference(2)].position
	if position.known&1 != 0 {
		t.Fatalf("old-room retain inherited the new room's x: %+v", position)
	}
}

func TestLeaderCanImmediatelyReenterClearedGate(t *testing.T) {
	now := time.Unix(100, 0)
	world, self, leader, enemy := navigationTestWorld(now)
	delete(world.actors, enemy)
	world.entryFrom, world.entryFromKnown = [2]byte{1, 0}, true
	world.room, world.roomKnown = [2]byte{0, 0}, true
	// Lorien: the gate is only 34 pixels beyond the human's spawn.
	world.actors[leader] = partyDungeonActor{room: world.room, position: partyDungeonPosition{x: 969, y: 188, known: 7}}
	world.actors[self] = partyDungeonActor{room: world.room, position: partyDungeonPosition{x: 889, y: 188, known: 7}}
	if _, move, _ := world.planNavigation(self, leader, now, 70); move {
		t.Fatal("stationary leader pulled the party back into the entrance")
	}
	actor := world.actors[leader]
	actor.position.x, actor.position.y = 1003, 209
	world.actors[leader] = actor
	for i := 1; i <= 20; i++ {
		pos, _, _ := world.planNavigation(self, leader, now.Add(time.Duration(i)*partyDungeonNavigationInterval), 70)
		member := world.actors[self]
		member.position = pos
		world.actors[self] = member
	}
	pos := world.actors[self].position
	if math.Abs(float64(pos.x-1003)) > 8 || math.Abs(float64(pos.y-209)) > 6 {
		t.Fatalf("member still outside the gate: %+v", pos)
	}
}
