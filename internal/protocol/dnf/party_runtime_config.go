package dnf

import (
	"strings"
	"sync/atomic"

	"robot/internal/shared"
)

const (
	defaultPartyRelayPort        = 7200
	defaultPartyRobotAccountFrom = 17000000
	defaultPartyRobotAccountTo   = 17000999
)

type partyRuntimeConfig struct {
	relayHost    string
	relayPort    int
	accountStart uint32
	accountEnd   uint32
	townGates    map[shared.MapAreaKey]struct{}
}

var partyRuntimeConfigValue atomic.Pointer[partyRuntimeConfig]

func init() {
	partyRuntimeConfigValue.Store(&partyRuntimeConfig{
		relayHost:    "127.0.0.1",
		relayPort:    defaultPartyRelayPort,
		accountStart: defaultPartyRobotAccountFrom,
		accountEnd:   defaultPartyRobotAccountTo,
	})
}

func ConfigurePartyRelayHost(host string) {
	host = strings.TrimSpace(host)
	if host == "" {
		host = "127.0.0.1"
	}
	updatePartyRuntimeConfig(func(cfg *partyRuntimeConfig) {
		cfg.relayHost = host
	})
}

func ConfigurePartyRelayPort(port int) {
	if port <= 0 || port > 65535 {
		port = defaultPartyRelayPort
	}
	updatePartyRuntimeConfig(func(cfg *partyRuntimeConfig) {
		cfg.relayPort = port
	})
}

func ConfigurePartyRobotAccountRange(start, end int) {
	if start <= 0 || end < start || uint64(end) > uint64(^uint32(0)) {
		start = defaultPartyRobotAccountFrom
		end = defaultPartyRobotAccountTo
	}
	updatePartyRuntimeConfig(func(cfg *partyRuntimeConfig) {
		cfg.accountStart = uint32(start)
		cfg.accountEnd = uint32(end)
	})
}

// ConfigurePartyTownGates publishes the private room areas declared by the
// current PVF. A follower waits outside these rooms: they do not broadcast
// their occupants' departure to other clients.
func ConfigurePartyTownGates(maps []shared.MapCatalogItem) {
	gates := make(map[shared.MapAreaKey]struct{})
	for _, area := range maps {
		if area.Gate {
			gates[shared.MapAreaKey{Village: area.Village, Area: area.Area}] = struct{}{}
		}
	}
	updatePartyRuntimeConfig(func(cfg *partyRuntimeConfig) { cfg.townGates = gates })
}

func isPartyTownGate(village, area uint8) bool {
	_, gate := partyRuntimeConfigValue.Load().townGates[shared.MapAreaKey{Village: int(village), Area: int(area)}]
	return gate
}

func updatePartyRuntimeConfig(update func(*partyRuntimeConfig)) {
	for {
		current := partyRuntimeConfigValue.Load()
		next := *current
		update(&next)
		if partyRuntimeConfigValue.CompareAndSwap(current, &next) {
			return
		}
	}
}

func currentPartyRelayPort() int {
	return partyRuntimeConfigValue.Load().relayPort
}

func currentPartyRelayHost() string {
	return partyRuntimeConfigValue.Load().relayHost
}

func isPartyRobotAccount(accountID uint32) bool {
	cfg := partyRuntimeConfigValue.Load()
	return accountID >= cfg.accountStart && accountID <= cfg.accountEnd
}

func (r *RobotVo) isPartyRobotAccount(accountID uint32) bool {
	// Existing sessions retain their identity when the creation range changes.
	if accountID != 0 && (accountID == r.UID || r.Controller != nil && r.Controller.Find(int(accountID)) != nil) {
		return true
	}
	return isPartyRobotAccount(accountID)
}
