package dnf

import (
	"bytes"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestGunnerBulletsMatchOriginalUpAndDownCreates(t *testing.T) {
	// Independent original-client captures, 2026-12-02: bowgun-capture-stop
	// and bowgun-left-stop. They include an actual 22014 HIT/HP_DAMAGE chain.
	for _, tc := range []struct {
		name, data  string
		job, weapon int
		owner       uint16
		unique      uint16
		x, y        float32
		right, down bool
		rotation    [3]int16
	}{
		{"male-revolver-up-right", "000011010100ffffffff0100f15500000000000000f08a330100ffcf048503000046010000770000002003000020030000010003001300f4010000646400000000000000000000000100", 2, 0, 1, 0x338a, 854, 326, true, false, [3]int16{1, 3, 19}},
		{"male-revolver-down-left", "000011010100ffffffff0100f25500000000000000f06f1b0110ffcf0411030000460100005a00000020030000200300000300edff6ffff4010000646400000000000000000000000100", 2, 0, 1, 0x1b6f, 832, 326, false, true, [3]int16{3, -19, -145}},
		{"male-automatic-up-right", "000011010100ffffffff0100f45500000000000000f0450e0140ffcf04850300004601000077000000bc020000bc020000ffffb0ff90010000646400000000000000000000000100", 2, 1, 1, 0x0e45, 854, 326, true, false, [3]int16{-1, 0, -80}},
		{"male-automatic-down-left", "000011010100ffffffff0100f55500000000000000f0c4600110ffcf0412030000460100005a000000bc020000bc020000ffffedff07ff90010000646400000000000000000000000100", 2, 1, 1, 0x60c4, 833, 326, false, true, [3]int16{-1, -19, -249}},
		{"male-bowgun-up-right", "000011010400ffffffff0100fd5500000000000000f0d2780100ffcf04890300004e01000077000000ee020000ee020000fffffdff64ffc2010000646400000000000000000000000100", 2, 4, 4, 0x78d2, 858, 334, true, false, [3]int16{-1, -3, -156}},
		{"male-bowgun-down-left", "000011010400ffffffff0100fe5500000000000000f03fd50110ffcf04070300004e0100005a000000ee020000ee0200000400efff0800c2010000646400000000000000000000000100", 2, 4, 4, 0xd53f, 822, 334, false, true, [3]int16{4, -17, 8}},
		{"female-revolver-up-right", "000011010100ffffffff0100f15500000000000000f0cc1f0100ffcf0499030000560100006800000020030000200300000300fdff20fff4010000646400000000000000000000000100", 5, 0, 1, 0x1fcc, 874, 342, true, false, [3]int16{3, -3, -224}},
		{"female-revolver-down-left", "000011010100ffffffff0100f25500000000000000f05b990110ffcf042a030000560100004f00000020030000200300000400e9fff8fef4010000646400000000000000000000000100", 5, 0, 1, 0x995b, 853, 342, false, true, [3]int16{4, -23, -264}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			weapon := partyGunnerWeapons[[2]int{tc.job, tc.weapon}]
			body, ref := buildPartyGunnerBullet(weapon, tc.owner, tc.unique, partyDungeonPosition{x: tc.x, y: tc.y, known: 7}, tc.right, tc.down, tc.rotation, 0x12345678)
			data, sender, ok := decodePartyPassiveObjectBody(body)
			if !ok || sender != tc.owner || ref != [4]byte{0, 0xf0, byte(tc.unique), byte(tc.unique >> 8)} || !bytes.Equal(data, mustPartyHex(t, tc.data)) {
				t.Fatalf("create=%x sender=%d ref=%x", data, sender, ref)
			}
		})
	}
}

func TestGunnerBowgunPreparesThenFiresAnIndependentProjectile(t *testing.T) {
	now := time.Now()
	r, self, enemy := basicAttackTestRobot(t, now)
	r.partySkillJob = 2
	r.characterResources.weaponTypeKnown, r.characterResources.weaponType = true, 4
	actor := r.partyDungeonWorld.actors[enemy]
	actor.position.x = 300 // Beyond the previous melee-only casting distance.
	r.partyDungeonWorld.actors[enemy] = actor
	receiver, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	sender, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	remote := receiver.LocalAddr().(*net.UDPAddr)
	r.partyPeers[0].outerIP, r.partyPeers[0].port = remote.IP, uint16(remote.Port)
	readState := func(want []byte) {
		t.Helper()
		buf := make([]byte, 4096)
		receiver.SetReadDeadline(time.Now().Add(time.Second))
		n, _, err := receiver.ReadFromUDP(buf)
		if err != nil {
			t.Fatal(err)
		}
		bodies, ok := partyDungeonFrameBodies(buf[:n])
		if !ok || len(bodies) != 2 {
			t.Fatalf("frame=%x", buf[:n])
		}
		plain := bytes.Clone(bodies[1][7:])
		for i := range plain {
			plain[i] ^= 0x7e
		}
		if plain[4] != 8 || int(binary.LittleEndian.Uint16(plain[5:7])) != len(want) || !bytes.Equal(plain[7:len(plain)-2], want) {
			t.Fatalf("state=%x want=%x", plain, want)
		}
	}
	if !r.tryPartyBasicAttackUnsafe(sender, now) {
		t.Fatal("prepare not sent")
	}
	readState([]byte{0})
	if len(r.partyBasicProjectiles) != 0 || r.partyBasicAttackStep != 1 || r.partyBasicAttackNextAt != now.Add(200*time.Millisecond) {
		t.Fatal("preparation emitted a bullet or lost its fire stage")
	}
	r.buildPartyTQOSRepliesUnsafe(buildPartyTQOSAck(0, 0), 1, r.partyPeers[0])
	fire := now.Add(200 * time.Millisecond)
	if !r.tryPartyBasicAttackUnsafe(sender, fire) {
		t.Fatal("fire not sent")
	}
	readState([]byte{0, 1})
	if len(r.partyBasicProjectiles) != 1 || r.partyBasicAttackStep != 0 {
		t.Fatal("firing did not queue exactly one bullet")
	}
	object := r.partyBasicProjectiles[0]
	data, owner, ok := decodePartyPassiveObjectBody(object.body)
	if !ok || owner != 5 || !bytes.Equal(data[2:6], self[:]) || object.objectIndex != 22014 || object.due != fire.Add(63*time.Millisecond) || object.lifetime != 450*time.Millisecond || !object.stopOnHit {
		t.Fatalf("object=%+v data=%x", object, data)
	}
}

func TestGunnerNavigationStopsAtProjectileDistanceAndAlignsLane(t *testing.T) {
	now := time.Now()
	world, self, leader, enemy := navigationTestWorld(now)
	actor := world.actors[enemy]
	actor.position.x, actor.position.y = 600, 320
	world.actors[enemy] = actor
	for i := 0; i < 40; i++ {
		position, move, active := world.planNavigation(self, leader, now.Add(time.Duration(i)*partyDungeonNavigationInterval), 240)
		if !active || position.x > 360 {
			t.Fatalf("approached beyond projectile distance: %+v", position)
		}
		if move {
			actor := world.actors[self]
			actor.position = position
			world.actors[self] = actor
		}
	}
	position := world.actors[self].position
	if position.x < 352 || position.y < 314 || position.y > 326 {
		t.Fatalf("did not align at projectile distance: %+v", position)
	}
}
