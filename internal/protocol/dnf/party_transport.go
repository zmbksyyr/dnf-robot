package dnf

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"

	foundationlog "robot/internal/foundation/log"
	"robot/internal/shared"
)

const (
	partyDefaultUDPMTU   = 1472
	partyUDPWriteTimeout = 500 * time.Millisecond
)

func (r *RobotVo) sendPartyOptionUnsafe() bool {
	if r.State != StateRun || !r.partyOptionReady || r.partyOptionSent {
		return false
	}
	var body [80]byte
	binary.LittleEndian.PutUint32(body[0:4], gameEtcOptionSize)
	copy(body[4:], r.partyOptionData[:])
	pkt, err := buildSendPacket(200, uint16(r.PacketID), body[:], r.Cipher)
	r.PacketID++
	if err != nil {
		recordPartyDebugPacket(r.UID, 0, "TX", "GAME", "PARTY_OPTION", "FAIL", "build: "+err.Error(), nil)
		foundationlog.Robotf("[PARTY_OPTION_BUILD_ERROR] uid=%d err=%v\n", r.UID, err)
		return false
	}
	if !r.sendRaw(pkt) {
		recordPartyDebugPacket(r.UID, 0, "TX", "GAME", "PARTY_OPTION", "FAIL", "send rejected", pkt)
		foundationlog.Robotf("[PARTY_OPTION_SEND_ERROR] uid=%d\n", r.UID)
		return false
	}
	recordPartyDebugPacket(r.UID, 0, "TX", "GAME", "PARTY_OPTION", "OK", "allow_party_and_guild options sent", pkt)
	r.partyOptionSent = true
	return true
}

func (r *RobotVo) sendNATInfoUnsafe() bool {
	return r.sendNATInfoUpdateUnsafe(false)
}

func (r *RobotVo) sendNATInfoUpdateUnsafe(force bool) bool {
	if r.State != StateRun || (!force && r.natInfoSent) || r.Conn == nil {
		return false
	}
	addr, ok := r.Conn.LocalAddr().(*net.TCPAddr)
	if !ok {
		return false
	}
	if r.partyUDPConn == nil {
		if !r.startPartyUDPUnsafe(addr) {
			return false
		}
	} else {
		r.ensurePartyUDPLoopUnsafe()
	}
	udpAddr, ok := r.partyUDPConn.LocalAddr().(*net.UDPAddr)
	if !ok || udpAddr.Port <= 0 || udpAddr.Port > 0xffff {
		return false
	}
	mtu := r.partyUDPMTU
	if mtu <= 0 {
		mtu = partyDefaultUDPMTU
	}
	body, ok := buildNATInfoPayload(udpAddr.IP, uint16(udpAddr.Port), mtu)
	if !ok {
		return false
	}
	pkt, err := buildSendPacket(2, uint16(r.PacketID), body, r.Cipher)
	r.PacketID++
	if err != nil {
		recordPartyDebugPacket(r.UID, 0, "TX", "GAME", "NAT_INFO", "FAIL", "build: "+err.Error(), nil)
		foundationlog.Robotf("[NAT_BUILD_ERROR] uid=%d err=%v\n", r.UID, err)
		return false
	}
	if !r.sendRaw(pkt) {
		recordPartyDebugPacket(r.UID, 0, "TX", "GAME", "NAT_INFO", "FAIL", "send rejected", pkt)
		foundationlog.Robotf("[NAT_SEND_ERROR] uid=%d\n", r.UID)
		return false
	}
	recordPartyDebugPacket(r.UID, 0, "TX", "GAME", "NAT_INFO", "OK", partyDebugNote("ip=%s port=%d mtu=%d", udpAddr.IP, udpAddr.Port, mtu), pkt)
	r.natInfoSent = true
	return true
}

func (r *RobotVo) flushPartyRuntimeUnsafe(conn *net.UDPConn, now time.Time) {
	r.flushPartyTQOSRepliesUnsafe(conn, now)
	// Drain transport ACKs while command 7 is pending, but keep actor frames
	// and retries paused. Rejection preserves this character and resumes them;
	// acceptance clears them through the normal return-to-selection cleanup.
	if r.ReturnSelectPending {
		return
	}
	if !shared.PartySkillEnabled() {
		r.cancelPartySkillCastsUnsafe(now)
	}
	r.flushPartyReliableUnsafe(conn, now)
	r.flushPartyResourcesUnsafe(conn, now)
	r.flushTownFollowUnsafe(now)
	r.flushPartyReceivedHitUnsafe(conn, now)
	r.flushPartyDungeonFollowUnsafe(conn, now)
	r.flushPartyDungeonSkillUnsafe(conn, now)
	r.flushPartyBasicProjectilesUnsafe(conn, now)
}

func (r *RobotVo) sendPartyTransportUnsafe(conn *net.UDPConn, peer partyIPPeer, route byte, payload []byte) (string, error) {
	switch route {
	case 1:
		alternate := peer.slotKnown && peer.slot < 4 && r.partyRouteFailures[peer.slot][route] > 0
		remote, endpointSource, ok := partyPeerUDPAddrForNetwork(peer, r.partyUDPNetwork, alternate)
		if !ok {
			err := fmt.Errorf("party peer UDP endpoint is unavailable")
			r.markPartyRouteFailureUnsafe(peer, route, time.Now(), err.Error())
			return "", err
		}
		if conn == nil {
			err := fmt.Errorf("party UDP socket is unavailable")
			r.markPartyRouteFailureUnsafe(peer, route, time.Now(), err.Error())
			return remote.String(), err
		}
		mtu := r.partyUDPMTU
		if mtu <= 0 {
			mtu = partyDefaultUDPMTU
		}
		err := writePartyUDPDatagramWithMTU(conn, payload, remote, mtu)
		decision := "OK"
		if err != nil {
			decision = "FAIL"
		}
		note := ""
		if partyDebugEnabled() {
			note = "dst=" + remote.String() + " endpoint=" + endpointSource
		}
		recordPartyTransportFrames(r.UID, peer.accID, "TX", "UDP", route, decision, note, payload)
		if err != nil {
			r.markPartyRouteFailureUnsafe(peer, route, time.Now(), err.Error())
		}
		return remote.String(), err
	case 2:
		if peer.accID == 0 {
			err := fmt.Errorf("party peer account is unavailable")
			r.markPartyRouteFailureUnsafe(peer, route, time.Now(), err.Error())
			return "relay", err
		}
		relay := r.partyRelayConn
		if relay == nil {
			err := fmt.Errorf("party relay is unavailable")
			r.markPartyRouteFailureUnsafe(peer, route, time.Now(), err.Error())
			return "relay", err
		}
		packet, err := buildPartyRelayPacket(1, r.UID, peer.accID, payload)
		if err != nil {
			r.markPartyRouteFailureUnsafe(peer, route, time.Now(), err.Error())
			return "relay", err
		}
		err = r.enqueuePartyRelayPacketUnsafe(relay, packet)
		decision := "QUEUED"
		if err != nil {
			decision = "FAIL"
		}
		recordPartyTransportFrames(r.UID, peer.accID, "TX", "RELAY", route, decision, "dst=relay", payload)
		if err != nil && r.partyRelayConn == relay {
			r.detachPartyRelayConnUnsafe(relay)
			_ = relay.Close()
		}
		return "relay", err
	default:
		return "", fmt.Errorf("unsupported party route %d", route)
	}
}

func recordPartyTransportFrames(uid, peer uint32, direction, channel string, route byte, decision, suffix string, payload []byte) {
	recordPartyDebugTransport(uid, peer, direction, channel, route, decision, suffix, payload)
}

func writePartyUDPDatagram(conn *net.UDPConn, payload []byte, remote *net.UDPAddr) error {
	return writePartyUDPDatagramWithMTU(conn, payload, remote, partyDefaultUDPMTU)
}

func writePartyUDPDatagramWithMTU(conn *net.UDPConn, payload []byte, remote *net.UDPAddr, mtu int) error {
	if conn == nil || remote == nil {
		return fmt.Errorf("party UDP destination is unavailable")
	}
	if mtu <= 0 || mtu > partyDefaultUDPMTU {
		mtu = partyDefaultUDPMTU
	}
	if len(payload) > mtu {
		return fmt.Errorf("party UDP payload size %d exceeds MTU %d", len(payload), mtu)
	}
	if err := conn.SetWriteDeadline(time.Now().Add(partyUDPWriteTimeout)); err != nil {
		return err
	}
	n, err := conn.WriteToUDP(payload, remote)
	if err != nil {
		return err
	}
	if n != len(payload) {
		return io.ErrShortWrite
	}
	return nil
}

func buildNATInfoPayload(ip net.IP, port uint16, mtu int) ([]byte, bool) {
	ipv4 := ip.To4()
	if ipv4 == nil {
		return nil, false
	}
	const (
		marker = "robot"
	)
	body := make([]byte, 24)
	body[0] = 1
	copy(body[1:5], ipv4)
	copy(body[5:9], ipv4)
	binary.BigEndian.PutUint16(body[9:11], port)
	if mtu <= 0 || mtu > partyDefaultUDPMTU {
		mtu = partyDefaultUDPMTU
	}
	binary.LittleEndian.PutUint32(body[11:15], uint32(mtu))
	binary.LittleEndian.PutUint32(body[15:19], uint32(len(marker)))
	copy(body[19:], marker)
	return body, true
}

func partyUDPMTUForConn(conn *net.UDPConn) int {
	if conn == nil {
		return partyDefaultUDPMTU
	}
	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return partyDefaultUDPMTU
	}
	return partyUDPMTUForIP(addr.IP)
}

func partyUDPMTUForIP(ip net.IP) int {
	ip = ip.To4()
	if ip == nil {
		return partyDefaultUDPMTU
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return partyDefaultUDPMTU
	}
	for _, iface := range interfaces {
		addrs, addrErr := iface.Addrs()
		if addrErr != nil {
			continue
		}
		for _, addr := range addrs {
			candidate, _, parseErr := net.ParseCIDR(addr.String())
			if parseErr != nil || !candidate.Equal(ip) {
				continue
			}
			payloadMTU := iface.MTU - 28
			if payloadMTU > 0 && payloadMTU < partyDefaultUDPMTU {
				return payloadMTU
			}
			return partyDefaultUDPMTU
		}
	}
	return partyDefaultUDPMTU
}

func groupPartyTransportFrames(frames [][]byte, maxSize int) ([][]byte, error) {
	if maxSize <= 0 {
		return nil, fmt.Errorf("invalid party transport group limit %d", maxSize)
	}
	groups := make([][]byte, 0, len(frames))
	for _, frame := range frames {
		if len(frame) == 0 {
			continue
		}
		if len(frame) > maxSize {
			return nil, fmt.Errorf("party transport frame size %d exceeds limit %d", len(frame), maxSize)
		}
		last := len(groups) - 1
		if last < 0 || len(groups[last])+len(frame) > maxSize {
			groups = append(groups, append([]byte(nil), frame...))
			continue
		}
		groups[last] = append(groups[last], frame...)
	}
	return groups, nil
}
