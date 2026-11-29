package dnf

import (
	"database/sql/driver"
	"math"
	"testing"

	"robot/internal/shared"
)

func TestValidOnlineUserSeparatesDatabaseCIDFromCharacterSlot(t *testing.T) {
	valid := shared.RuntimeOnlineUser{
		UID: 17000001, CID: 900001, CharacterSlot: 7, IP: "127.0.0.1", Port: 10011,
		MaxReconnect: 2, ReconnectDelay: 5000,
		BirthVillage: 1, BirthArea: 2, BirthGateArea: 3, BirthX: 100, BirthY: 200,
	}
	if !validOnlineUser(valid) {
		t.Fatal("valid online user was rejected")
	}

	type testCase struct {
		name   string
		mutate func(*shared.RuntimeOnlineUser)
	}
	tests := []testCase{
		{name: "zero cid", mutate: func(user *shared.RuntimeOnlineUser) { user.CID = 0 }},
		{name: "negative cid", mutate: func(user *shared.RuntimeOnlineUser) { user.CID = -1 }},
		{name: "slot negative", mutate: func(user *shared.RuntimeOnlineUser) { user.CharacterSlot = -1 }},
		{name: "slot overflow", mutate: func(user *shared.RuntimeOnlineUser) { user.CharacterSlot = math.MaxUint8 + 1 }},
		{name: "village negative", mutate: func(user *shared.RuntimeOnlineUser) { user.BirthVillage = -1 }},
		{name: "area overflow", mutate: func(user *shared.RuntimeOnlineUser) { user.BirthArea = math.MaxUint8 + 1 }},
		{name: "gate overflow", mutate: func(user *shared.RuntimeOnlineUser) { user.BirthGateArea = math.MaxUint8 + 1 }},
		{name: "x negative", mutate: func(user *shared.RuntimeOnlineUser) { user.BirthX = -1 }},
		{name: "y overflow", mutate: func(user *shared.RuntimeOnlineUser) { user.BirthY = math.MaxUint16 + 1 }},
		{name: "guild member generic agit entry", mutate: func(user *shared.RuntimeOnlineUser) {
			user.GuildID = 2
			user.BirthVillage = shared.GuildAgitVillage
		}},
	}
	if uint64(^uint(0)) > math.MaxUint32 {
		tests = append(tests,
			testCase{name: "uid overflow", mutate: func(user *shared.RuntimeOnlineUser) { user.UID = int(uint64(math.MaxUint32) + 1) }},
			testCase{name: "cid overflow", mutate: func(user *shared.RuntimeOnlineUser) { user.CID = int(uint64(math.MaxUint32) + 1) }},
			testCase{name: "reconnect delay overflow", mutate: func(user *shared.RuntimeOnlineUser) { user.ReconnectDelay = int(uint64(math.MaxUint32) + 1) }},
		)
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			user := valid
			test.mutate(&user)
			if validOnlineUser(user) {
				t.Fatalf("invalid online user was accepted: %+v", user)
			}
		})
	}
}

func TestLoadOnlineGuildIDUsesCurrentCharacterMembership(t *testing.T) {
	for _, test := range []struct {
		name  string
		value int64
	}{
		{name: "member", value: 7},
		{name: "seceded", value: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			drv := &blockingStoreDriver{
				release: make(chan struct{}),
				columns: []string{"guild_id"},
				rows:    [][]driver.Value{{test.value}},
			}
			close(drv.release)
			db := openStoreTestDB(t, drv)
			got, err := loadOnlineGuildID(db, 17000044, 51)
			if err != nil || got != int(test.value) {
				t.Fatalf("guild_id=%d err=%v, want %d", got, err, test.value)
			}
		})
	}
}

func TestRefreshGuildIDUpdatesRuntimeLoginInfoAndSnapshot(t *testing.T) {
	drv := &blockingStoreDriver{
		release: make(chan struct{}),
		columns: []string{"guild_id"},
		rows:    [][]driver.Value{{int64(0)}},
	}
	close(drv.release)
	db := openStoreTestDB(t, drv)
	r := NewRobotVo(db)
	r.UID, r.CID, r.GuildID = 17000044, 51, 7
	r.LoginInfo.GuildID = 7
	if !r.refreshGuildIDUnsafe() {
		t.Fatal("runtime guild refresh failed")
	}
	if r.GuildID != 0 || r.LoginInfo.GuildID != 0 {
		t.Fatalf("runtime guild state=%d login_info=%d, want 0", r.GuildID, r.LoginInfo.GuildID)
	}
	snapshot := r.Snapshot()
	if snapshot.GuildID != 0 {
		t.Fatalf("runtime snapshot guild_id=%d, want 0", snapshot.GuildID)
	}
}
