package dnf

import (
	"encoding/binary"
	"fmt"
	"time"

	foundationlog "robot/internal/foundation/log"
)

const (
	guildInviteNotification uint16 = 147
	guildInviteReplyCommand uint16 = 155
	guildInviteAccept       byte   = 1
	guildLeaveCommand       uint16 = 156
)

func (r *RobotVo) handleGuildPacketUnsafe(packet robotInboundPacket) {
	if packet.typ == guildLeaveCommand {
		r.handleGuildLeaveReplyUnsafe(packet)
		return
	}
	if packet.typ != guildInviteNotification || packet.flag != 0 || r.State != StateRun {
		return
	}

	guildNameSize, inviterNameSize, source, err := selectGuildInvitePacket(r.Cipher, packet.data, packet.isAnti)
	if err != nil {
		foundationlog.Robotf("[GUILD_INVITE_PARSE_WARN] uid=%d err=%v anti=%t size=%d\n", r.UID, err, packet.isAnti, packet.size)
	}

	var body [16]byte
	body[0] = guildInviteAccept
	pkt, err := buildSendPacket(guildInviteReplyCommand, uint16(r.PacketID), body[:], r.Cipher)
	if err != nil {
		foundationlog.Robotf("[GUILD_INVITE_ACCEPT_BUILD_ERROR] uid=%d err=%v\n", r.UID, err)
		return
	}
	if !r.sendRaw(pkt) {
		foundationlog.Robotf("[GUILD_INVITE_ACCEPT_SEND_ERROR] uid=%d\n", r.UID)
		return
	}
	r.PacketID++
	// The invite packet has no guild ID. Mark membership as pending immediately;
	// reconnecting will replace this sentinel with the persistent database value.
	if r.GuildID == 0 {
		r.GuildID = -1
	}
	foundationlog.Robotf("[GUILD_AUTO_ACCEPT] uid=%d guild_name_bytes=%d inviter_name_bytes=%d source=%s\n",
		r.UID, guildNameSize, inviterNameSize, source)
}

// LeaveGuild uses the normal self-secession request, then checks the durable
// membership. A successful socket write alone never confirms this action.
func (r *RobotVo) LeaveGuild() error {
	r.mu.Lock()
	if r.State != StateRun || r.Conn == nil || r.ReturnSelectPending {
		r.mu.Unlock()
		return fmt.Errorf("guild leave requires an online character")
	}
	if r.guildLeavePending != nil {
		r.mu.Unlock()
		return fmt.Errorf("guild leave is awaiting a server reply")
	}
	var body [16]byte // Four-byte empty target length plus cipher block padding.
	pkt, err := buildSendPacket(guildLeaveCommand, uint16(r.PacketID), body[:], r.Cipher)
	if err != nil {
		r.mu.Unlock()
		return err
	}
	done := make(chan error, 1)
	r.guildLeavePending = done
	if !r.sendRaw(pkt) {
		r.guildLeavePending = nil
		r.mu.Unlock()
		return fmt.Errorf("guild leave send failed")
	}
	r.PacketID++
	db, uid, cid := r.DB, int(r.UID), r.CID
	r.mu.Unlock()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case err = <-done:
		if err != nil {
			return err
		}
	case <-timer.C:
		// Keep the pending operation until a reply or close. The wire protocol
		// has no request ID with which to distinguish a late reply after retry.
		return fmt.Errorf("guild leave server confirmation timed out")
	}
	guildID, err := loadOnlineGuildID(db, uid, cid)
	if err != nil {
		return fmt.Errorf("guild leave persistence check: %w", err)
	}
	if guildID != 0 {
		return fmt.Errorf("guild leave persistence not confirmed: guild_id=%d", guildID)
	}
	return nil
}

func (r *RobotVo) finishGuildLeaveUnsafe(err error) {
	if r.guildLeavePending != nil {
		r.guildLeavePending <- err
		r.guildLeavePending = nil
	}
}

func (r *RobotVo) handleGuildLeaveReplyUnsafe(packet robotInboundPacket) {
	if packet.flag != 1 || r.guildLeavePending == nil {
		return
	}
	candidates, _ := recvBodyCandidates(r.Cipher, packet.data, packet.isAnti)
	for _, candidate := range candidates {
		body := candidate.body
		if len(body) < 2 {
			continue
		}
		if body[0] == 0 {
			r.finishGuildLeaveUnsafe(fmt.Errorf("guild leave rejected: server error %d", body[1]))
			return
		}
		if body[0] != 1 || body[1] != 0 {
			continue
		}
		// Success carries two length-prefixed names; validate both before
		// changing membership, including when trying the plain-body fallback.
		tail := body[2:]
		valid := true
		for range 2 {
			if len(tail) < 4 {
				valid = false
				break
			}
			n := uint64(binary.LittleEndian.Uint32(tail))
			if n == 0 || n > uint64(len(tail)-4) {
				valid = false
				break
			}
			tail = tail[4+int(n):]
		}
		if !valid {
			continue
		}
		r.GuildID = 0
		r.LoginInfo.GuildID = 0
		r.publishSnapshotUnsafe()
		foundationlog.Robotf("[GUILD_LEAVE_CONFIRMED] uid=%d cid=%d source=%s\n", r.UID, r.CID, candidate.source)
		r.finishGuildLeaveUnsafe(nil)
		return
	}
}
