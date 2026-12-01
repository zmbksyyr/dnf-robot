package dnf

import (
	"bytes"
	"database/sql/driver"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestLeaveGuildRequiresReplyAndPersistentMembership(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      []byte
		persisted int64
		close     bool
		wantError string
	}{
		{name: "confirmed", body: append([]byte{1, 0}, guildInviteTestBody([]byte("guild"), []byte("robot"))...)},
		{name: "not persisted", body: append([]byte{1, 0}, guildInviteTestBody([]byte("guild"), []byte("robot"))...), persisted: 7, wantError: "persistence not confirmed"},
		{name: "no guild", body: []byte{0, 34}, persisted: 7, wantError: "server error 34"},
		{name: "guild area", body: []byte{0, 19}, persisted: 7, wantError: "server error 19"},
		{name: "closed", close: true, persisted: 7, wantError: "session closed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			drv := &blockingStoreDriver{release: make(chan struct{}), columns: []string{"guild_id"}, rows: [][]driver.Value{{tc.persisted}}}
			close(drv.release)
			r := NewRobotVo(openStoreTestDB(t, drv))
			r.UID, r.CID, r.GuildID, r.LoginInfo.GuildID = 17000044, 51, 7, 7
			r.State, r.Cipher, r.PacketID = StateRun, newPartyTestCipher(t), 41
			client, server := net.Pipe()
			defer server.Close()
			defer client.Close()
			r.Conn = client
			want, err := buildSendPacket(156, 41, make([]byte, 16), r.Cipher)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- r.LeaveGuild() }()
			server.SetReadDeadline(time.Now().Add(time.Second))
			got := make([]byte, len(want))
			if _, err := io.ReadFull(server, got); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("self request = %x, want %x", got, want)
			}
			if err := r.LeaveGuild(); err == nil || !strings.Contains(err.Error(), "awaiting") {
				t.Fatalf("duplicate request = %v", err)
			}
			select {
			case err := <-done:
				t.Fatalf("write was treated as confirmation: %v", err)
			default:
			}
			r.mu.Lock()
			if tc.close {
				r.closeOutUnsafe()
			} else {
				// Neither a malformed response nor the wrong flag confirms it.
				malformed := makeEncryptedPartyRecvPacket(t, r.Cipher, 156, append([]byte{1, 0}, make([]byte, 14)...))
				r.parsePacket(malformed)
				malformed[0] = 1
				r.parsePacket(malformed)
				if r.guildLeavePending == nil || r.GuildID != 7 {
					t.Fatal("malformed reply changed membership")
				}
				body := make([]byte, alignTo16(len(tc.body)))
				copy(body, tc.body)
				raw := makeEncryptedPartyRecvPacket(t, r.Cipher, 156, body)
				raw[0] = 1
				r.parsePacket(raw)
			}
			if r.guildLeavePending != nil {
				t.Fatal("completed request still pending")
			}
			if !tc.close && len(tc.body) > 0 && tc.body[0] == 1 {
				if r.GuildID != 0 || r.LoginInfo.GuildID != 0 || r.lastSnapshot.Load().GuildID != 0 {
					t.Fatal("confirmed reply did not refresh membership")
				}
			} else if r.GuildID != 7 {
				t.Fatal("failure changed membership")
			}
			r.mu.Unlock()
			select {
			case err := <-done:
				if tc.wantError == "" && err != nil || tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
					t.Fatalf("LeaveGuild = %v, want %q", err, tc.wantError)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("reply did not complete request")
			}
		})
	}
}

func TestLeaveGuildOffline(t *testing.T) {
	if err := NewRobotVo(nil).LeaveGuild(); err == nil {
		t.Fatal("offline leave succeeded")
	}
}
