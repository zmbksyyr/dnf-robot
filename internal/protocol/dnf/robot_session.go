package dnf

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"robot/internal/foundation/lockhub"
	foundationlog "robot/internal/foundation/log"
	"robot/internal/protocol/dnf/crypt"
)

const (
	robotSocketReadBufferSize = 32 * 1024
	robotSocketWriteTimeout   = 2 * time.Second
)

var robotSocketReadBufferPool = sync.Pool{New: func() interface{} {
	return make([]byte, robotSocketReadBufferSize)
}}

type robotDialFunc func(gameIP string, gamePort int, localIP string) (net.Conn, error)
type robotDialContextFunc func(ctx context.Context, gameIP string, gamePort int, localIP string) (net.Conn, error)

type ClientState int

const (
	StateStop  ClientState = 0
	StateInit  ClientState = 1
	StateLogin ClientState = 2
	StateRun   ClientState = 3
	StateClean ClientState = 4
	StateWrong ClientState = 5
	// StateSelect is the authenticated character-selection state reached by
	// the game's normal small logout. The old character has been saved and
	// unloaded, but the account connection remains available for re-selection.
	StateSelect ClientState = 6
)

type DisconnectReason int

const (
	NoDisconnect  DisconnectReason = 0
	BadTokenOrCid DisconnectReason = 10
	BadUid        DisconnectReason = 11
	RepeatLogin   DisconnectReason = 12
	PunishReason  DisconnectReason = 26
	// Original game sends 36 when character inventory validation rejects login.
	// Reconnecting with the same persisted items cannot repair this failure.
	InventoryRejected DisconnectReason = 36
)

type ClientError int

const (
	NoneError         ClientError = 0
	ConnectError      ClientError = 1
	StartRecvError    ClientError = 2
	CloseError        ClientError = 3
	LoginSendError    ClientError = 4
	MaxReconnectError ClientError = 5
	NormalDropError   ClientError = 6
	BadTokenError     ClientError = 7
	BadCidError       ClientError = 8
	BadUidError       ClientError = 9
	RepeatLoginError  ClientError = 10
	PunishReasonError ClientError = 11
)

type UserLoginInfo struct {
	IP            string
	Port          int
	Token         [512]byte
	TokenSize     uint32
	UID           uint32
	CID           int
	GuildID       int
	CharacterSlot uint8
	MaxReConn     uint32
	ReDelay       uint32
	BirthPos      [4]uint32
	GateArea      uint32
}

type RobotVo struct {
	UID           uint32
	CID           int
	GuildID       int
	CharacterSlot uint8
	LoginIP       string
	LocalIP       string
	Conn          net.Conn
	Cipher        *crypt.DNFCipher
	State         ClientState
	LastError     ClientError

	Token                [512]byte
	TokenSize            uint32
	MaxReConn            uint32
	ConnCount            uint32
	ReDelay              uint32
	PacketID             uint32
	partyLoadingReportAt time.Time
	partyDungeonRoomAt   time.Time
	CurVillage           uint8
	CurArea              uint8
	CurX                 uint16
	CurY                 uint16
	GateArea             uint8
	NccSent              bool
	SelectCharacSent     bool
	characterUniqueID    uint16
	characterBaseInfo    characterBasicInfo
	characterResources   characterResourcePool
	characterLevel       characterLevelInfo
	sceneCategory        sceneCategoryInfo
	ReturnSelectPending  bool
	ReturnSelectRejected bool
	guildLeavePending    chan error
	RunStartTime         uint32
	IsWaitingItemList    bool
	MoveType             uint8
	DisconReason         DisconnectReason
	IP                   string
	Port                 int
	RobotTyp             int
	LastTradeID          uint16
	LastTradeState       bool
	TradeMoney           uint32
	tradeQuoteLoading    bool
	tradeQuotePending    bool
	tradeQuoteVersion    uint64
	tradeQuoteFailures   uint8

	TransactionArr             [24]*Transaction
	InfanMap                   map[int]Transaction
	inventoryNeedsSnapshot     bool
	inventoryChecksumRecords   map[int]string
	inventoryChecksumKnown     bool
	inventoryChecksumSeed      uint32
	inventoryChecksumSeedKnown bool

	PendingStoreTitle      string
	StoreDisplaySent       bool
	StoreDisplayAck        bool
	StoreDisplayRejected   bool
	StoreCreateRejected    bool
	LastStoreError         byte
	StoreCreated           bool
	LastStoreDisplay       []StoreInfo
	storeDisplayCandidates []StoreInfo
	storeDisplayRetryPlans [][]StoreInfo
	storeDisplayRetryIndex int
	storeInventoryVersion  uint64
	LoginInfo              UserLoginInfo

	DisjointCreateSent          bool
	DisjointDirectAck           bool
	DisjointActive              bool
	LastDisjointError           byte
	AfterRunDisjointCost        uint32
	partyOptionReady            bool
	partyOptionSent             bool
	partyOptionData             [gameEtcOptionSize]byte
	partyRecvSource             recvBodySource
	natInfoSent                 bool
	partySelfPeer               partyIPPeer
	partySelfRefreshAt          time.Time
	partySelfRefreshBackoff     time.Duration
	partySelfRefreshAttempts    uint8
	partyRealtimeUnique         [4]uint16
	partyRealtimeCandidate      [4]uint16
	partyRealtimeConfirmations  uint8
	partyRealtimeCandidateAt    time.Time
	partyHumanObserved          bool
	partyRecovery               bool
	partyRecoveryResumePending  bool
	partyRecoveryEpoch          uint64
	partyRecoveryCooldownUntil  time.Time
	partyPeers                  [4]partyIPPeer
	partyLeaderTransportUnique  uint16
	partyLeaderTransportAt      time.Time
	partyPendingPeer            uint16
	partyPendingUntil           time.Time
	partyInviteFallback         partyInviteFallbackState
	partyInviteTimer            *time.Timer
	partyInviteEpoch            uint64
	townEntityPositions         map[uint16]townEntityPosition
	townEntitySweepAt           time.Time
	townFollowNextAt            time.Time
	townFollowMoving            bool
	partyUDPConn                *net.UDPConn
	partyUDPMTU                 int
	partyUDPNetwork             *net.IPNet
	partyUDPRunning             bool
	partyUDPGeneration          uint64
	partySupervisorRun          bool
	partySupervisorEpoch        uint64
	partyRelayConn              net.Conn
	partyRelayConnecting        bool
	partyRelayGeneration        uint64
	partyRelayNextAt            time.Time
	partyRelayBackoff           time.Duration
	partyRelayDial              partyRelayDialFunc
	partyRelayWriter            *partyRelayWriter
	partyTQOSSeq                [4][3]uint32
	partyTQOSReliableSeq        [4][3]uint32
	partyTQOSReplies            [4][3]partyTQOSReliableReply
	partyReliablePending        [4][3][]partyReliablePending
	partyTQOSReceived           [4][3]partyTQOSReceiveWindow
	partyTQOSEpochs             [4][3]partyTQOSEpoch
	partyTQOSCodecs             [4][3]partyTQOSCodec
	partyTQOSCodecKnown         [4][3]bool
	partyRobotProbeAt           [4]time.Time
	partyRobotProbeCount        [4]uint8
	partyRobotPeerReady         [4]bool
	partyRobotRouteReady        [4][3]bool
	partyPeerRoute              [4]byte
	partyPeerRouteAt            [4]time.Time
	partyRouteActivityAt        [4][3]time.Time
	partyRouteBlockedUntil      [4][3]time.Time
	partyRouteFailures          [4][3]uint8
	partyRouteRecoveryAt        [4][3]time.Time
	partyRouteDiagAt            [4][3]time.Time
	partyUDPDiagAt              time.Time
	partyRuntimeDiagAt          time.Time
	partyDungeonFollowDiagAt    time.Time
	partyDungeonMoveDiagAt      time.Time
	partyDungeonSentDiagAt      time.Time
	partySkillInfoDiagAt        time.Time
	partySkillWireDumped        bool
	partyDungeonFollow          []partyDungeonFollowPending
	partyDungeonEnteredAt       time.Time
	partyDungeonInMap           bool
	partyDungeonReturnPending   bool
	partyDungeonIdentity        dungeonDefinitionIdentity
	partyDungeonIndividual      bool
	partyDungeonMovePending     bool
	partyDungeonLoading         bool
	partyDungeonLastAt          time.Time
	partyDungeonFlags           byte
	partyDungeonWorld           partyDungeonWorld
	partyDungeonLegacySkills    bool
	partySkillInfoKnown         bool
	partySkillLevels            [256]byte
	partySkillLastIndex         byte
	partySkillNextAt            time.Time
	partyBasicAttackNextAt      time.Time
	partyBasicAttackStep        byte
	partyBasicAttackTarget      [4]byte
	partyBasicProjectiles       []partyBasicProjectile
	partyBasicObjectUnique      uint16
	partySkillRecoverAt         time.Time
	partySkillBlockedUntil      time.Time
	partySkillLoaded            bool
	partySkillLoading           bool
	partySkillGeneration        uint64
	partySkillCatalogGeneration uint64
	partySkillJob               int
	partySkillCandidates        []partySkillCandidate
	partySkillReadyAt           map[byte]time.Time
	partySkillLoad              partySkillProfileLoadFunc

	mu     lockhub.Locker
	sendMu lockhub.Locker

	lastSnapshot atomic.Pointer[RobotSnapshot]

	DB *sql.DB

	recvBuffer    []byte
	recvSize      int
	recvMaxSize   int
	minBufferSize int

	loginReal    [512]byte
	loginEnd     [64]byte
	selectCharac [16]byte
	setPos       [8]byte
	setArea      [16]byte
	setPosStart  [8]byte

	Controller      *RobotDnfTask
	connectInFlight bool

	done chan struct{}
}

type RobotSnapshot struct {
	UID                  uint32
	CID                  int
	GuildID              int
	State                ClientState
	LastError            ClientError
	DisconnectReason     DisconnectReason
	Reconnects           uint32
	RunStartTime         uint32
	RobotType            int
	StoreDisplaySent     bool
	StoreDisplayAck      bool
	StoreDisplayItems    int
	StoreDisplayRejected bool
	StoreCreateRejected  bool
	LastStoreError       byte
	StoreCreated         bool
	DisjointCreateSent   bool
	DisjointDirectAck    bool
	DisjointActive       bool
	LastDisjointError    byte
	PartyActive          bool
	ReturnSelectPending  bool
	ReturnSelectRejected bool
	Village              uint8
	Area                 uint8
	X                    uint16
	Y                    uint16
}

func NewRobotVo(db *sql.DB) *RobotVo {
	r := &RobotVo{
		State:             StateStop,
		LastError:         NoneError,
		DisconReason:      NoDisconnect,
		minBufferSize:     4096,
		done:              make(chan struct{}),
		SelectCharacSent:  false,
		NccSent:           false,
		IsWaitingItemList: false,
		LastTradeState:    false,
		LastTradeID:       0,
		TradeMoney:        0,
		RobotTyp:          0,
		DB:                db,
		InfanMap:          make(map[int]Transaction),
	}

	tmpEnd := [64]byte{
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x08, 0x00, 0x00, 0x00, 0xF2, 0x03, 0x22,
		0xCF, 0x10, 0x4E, 0x91, 0xD0, 0x22, 0x67, 0x32,
		0x01, 0xC9, 0x3F, 0xAB, 0x01, 0x03, 0x00, 0x01,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	}
	copy(r.loginEnd[:], tmpEnd[:])

	tmpPos := [8]byte{0xDA, 0x01, 0xEA, 0x00, 0x05, 0x68, 0x00, 0x00}
	copy(r.setPos[:], tmpPos[:])

	tmpArea := [16]byte{0x01, 0x00, 0x11, 0x03, 0x9E, 0x00, 0x05, 0x01,
		0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	copy(r.setArea[:], tmpArea[:])

	tmpPosStart := [8]byte{0x11, 0x03, 0x00, 0x01, 0x05, 0x64, 0x00, 0x00}
	copy(r.setPosStart[:], tmpPosStart[:])

	return r
}

func (r *RobotVo) Snapshot() RobotSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.publishSnapshotUnsafe()
}

func (r *RobotVo) TrySnapshot() (RobotSnapshot, bool) {
	if r.mu.TryLock() {
		snapshot := r.publishSnapshotUnsafe()
		r.mu.Unlock()
		return snapshot, true
	}
	if snapshot := r.lastSnapshot.Load(); snapshot != nil {
		return *snapshot, false
	}
	return RobotSnapshot{}, false
}

func (r *RobotVo) publishSnapshotUnsafe() RobotSnapshot {
	snapshot := RobotSnapshot{
		UID:                  r.UID,
		CID:                  r.CID,
		GuildID:              r.GuildID,
		State:                r.State,
		LastError:            r.LastError,
		DisconnectReason:     r.DisconReason,
		Reconnects:           r.ConnCount,
		RunStartTime:         r.RunStartTime,
		RobotType:            r.RobotTyp,
		StoreDisplaySent:     r.StoreDisplaySent,
		StoreDisplayAck:      r.StoreDisplayAck,
		StoreDisplayItems:    len(r.LastStoreDisplay),
		StoreDisplayRejected: r.StoreDisplayRejected,
		StoreCreateRejected:  r.StoreCreateRejected,
		LastStoreError:       r.LastStoreError,
		StoreCreated:         r.StoreCreated,
		DisjointCreateSent:   r.DisjointCreateSent,
		DisjointDirectAck:    r.DisjointDirectAck,
		DisjointActive:       r.DisjointActive,
		LastDisjointError:    r.LastDisjointError,
		PartyActive:          r.partyActiveUnsafe(),
		ReturnSelectPending:  r.ReturnSelectPending,
		ReturnSelectRejected: r.ReturnSelectRejected,
		Village:              r.CurVillage,
		Area:                 r.CurArea,
		X:                    r.CurX,
		Y:                    r.CurY,
	}
	r.lastSnapshot.Store(&snapshot)
	return snapshot
}

func (r *RobotVo) Load(info UserLoginInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.LoginInfo = info
	r.IP = info.IP
	r.Port = info.Port
	r.UID = info.UID
	r.CID = info.CID
	r.GuildID = info.GuildID
	r.CharacterSlot = info.CharacterSlot
	r.MaxReConn = info.MaxReConn
	r.ReDelay = info.ReDelay
	r.TokenSize = info.TokenSize
	if r.TokenSize > 512 {
		r.TokenSize = 512
	}
	copy(r.Token[:], info.Token[:r.TokenSize])
	r.CurVillage = uint8(info.BirthPos[0])
	r.CurArea = uint8(info.BirthPos[1])
	r.CurX = uint16(info.BirthPos[2])
	r.CurY = uint16(info.BirthPos[3])
	r.GateArea = uint8(info.GateArea)
	r.Cipher = crypt.NewDNFCipher()
	r.inventoryChecksumSeed, r.inventoryChecksumSeedKnown = 0, false
	r.characterUniqueID = 0
	r.characterBaseInfo = characterBasicInfo{}
	r.characterResources = characterResourcePool{}
	r.characterLevel = characterLevelInfo{}
	r.sceneCategory = sceneCategoryInfo{}
	r.partySkillInfoKnown = false
	r.partySkillLevels = [256]byte{}
	r.partySkillReadyAt = nil
	r.MoveType = 5
	r.SelectCharacSent = false
	r.ReturnSelectPending = false
	r.ReturnSelectRejected = false
	r.StoreDisplaySent = false
	r.StoreDisplayAck = false
	r.StoreDisplayRejected = false
	r.StoreCreateRejected = false
	r.LastStoreError = 0
	r.StoreCreated = false
	r.clearCharacterInventoryUnsafe()
	r.invalidateTradeQuoteUnsafe()
	r.clearTradeUnsafe()
	r.DisjointCreateSent = false
	r.DisjointDirectAck = false
	r.DisjointActive = false
	r.LastDisjointError = 0
	r.AfterRunDisjointCost = 0
	copy(r.partyOptionData[:], defaultPartyAcceptGameOptions())
	r.partyOptionReady = true
	r.partyOptionSent = false
	r.partyRecvSource = recvBodySourceUnknown
	r.natInfoSent = false
	r.stopPartySupervisorUnsafe()
	r.partySelfPeer = partyIPPeer{}
	r.partySelfRefreshAt = time.Time{}
	r.partySelfRefreshBackoff = 0
	r.partySelfRefreshAttempts = 0
	r.partyRealtimeUnique = [4]uint16{}
	r.partyRealtimeCandidate = [4]uint16{}
	r.partyRealtimeConfirmations = 0
	r.partyRealtimeCandidateAt = time.Time{}
	r.partyHumanObserved = false
	r.partyRecovery = false
	r.partyRecoveryResumePending = false
	r.partyRecoveryEpoch++
	r.partyRecoveryCooldownUntil = time.Time{}
	r.partyDungeonInMap = false
	r.partyDungeonReturnPending = false
	r.partyPeers = [4]partyIPPeer{}
	r.clearPartyPendingUnsafe()
	r.townEntityPositions = make(map[uint16]townEntityPosition)
	r.townEntitySweepAt = time.Time{}
	r.partyRelayNextAt = time.Time{}
	r.partyRelayBackoff = 0
	r.resetPartyTQOSTransportUnsafe()
	r.resetPartySkillProfileUnsafe()
	r.closePartyUDPUnsafe()
	r.closePartyRelayUnsafe()
	r.recvSize = 0
	r.Conn = nil
	r.LoginIP = info.IP
	r.LocalIP = "127.0.0.1"
	r.publishSnapshotUnsafe()
}

func (r *RobotVo) CloseOut() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closeOutUnsafe()
}

func (r *RobotVo) TryCloseOut() bool {
	if !r.mu.TryLock() {
		return false
	}
	defer r.mu.Unlock()
	r.closeOutUnsafe()
	return true
}

func (r *RobotVo) closeOutUnsafe() {
	r.finishGuildLeaveUnsafe(fmt.Errorf("guild leave interrupted: session closed"))
	r.partyDungeonInMap = false
	r.partyDungeonReturnPending = false
	r.inventoryChecksumSeed, r.inventoryChecksumSeedKnown = 0, false
	r.characterUniqueID = 0
	r.characterBaseInfo = characterBasicInfo{}
	r.characterResources = characterResourcePool{}
	r.characterLevel = characterLevelInfo{}
	r.sceneCategory = sceneCategoryInfo{}
	r.logPartyTransportClearedUnsafe("session closed")
	r.stopPartySupervisorUnsafe()
	if r.Conn != nil {
		r.Conn.Close()
		r.Conn = nil
	}
	r.closePartyUDPUnsafe()
	r.closePartyRelayUnsafe()
	r.clearPartyPendingUnsafe()
	r.recvBuffer = nil
	r.recvSize = 0
	// A RobotVo can outlive its socket briefly while the scheduler removes the
	// lease. Drop all packet, inventory and party caches at the lifecycle
	// boundary so a 500+ robot run does not retain per-session state after a
	// disconnect or cleanup operation.
	r.clearCharacterInventoryUnsafe()
	r.LastStoreDisplay = nil
	r.storeDisplayCandidates = nil
	r.storeDisplayRetryPlans = nil
	r.townEntityPositions = nil
	r.partyDungeonFollow = nil
	r.partySkillCandidates = nil
	r.partySkillReadyAt = nil
	r.partySkillLoad = nil
	r.resetPartyTQOSTransportUnsafe()
	r.invalidateTradeQuoteUnsafe()
	r.clearTradeUnsafe()
	r.State = StateStop
	r.publishSnapshotUnsafe()
}

func (r *RobotVo) prepareConnect(controller *RobotDnfTask) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if controller == nil || r.State != StateStop {
		return false
	}
	r.Controller = controller
	r.connectInFlight = false
	r.State = StateInit
	r.publishSnapshotUnsafe()
	return true
}

func (r *RobotVo) readyToConnect() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.State == StateInit && !r.connectInFlight
}

func (r *RobotVo) Connect() {
	r.mu.Lock()
	controller := r.Controller
	r.mu.Unlock()
	ctx := context.Background()
	if controller != nil {
		ctx = controller.context()
	}
	r.connectContext(ctx, dialRobotContext)
}

func (r *RobotVo) connect(dial robotDialFunc) {
	if dial == nil {
		return
	}
	r.connectContext(context.Background(), func(_ context.Context, gameIP string, gamePort int, localIP string) (net.Conn, error) {
		return dial(gameIP, gamePort, localIP)
	})
}

func (r *RobotVo) connectContext(ctx context.Context, dial robotDialContextFunc) {
	if dial == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-ctx.Done():
		return
	default:
	}
	r.mu.Lock()
	if r.State != StateInit || r.connectInFlight {
		r.mu.Unlock()
		return
	}
	r.connectInFlight = true
	gameIP := r.IP
	gamePort := r.Port
	localIP := r.LocalIP
	controller := r.Controller
	r.mu.Unlock()
	if controller == nil || !controller.isCurrent(r.UID, r) {
		r.mu.Lock()
		r.connectInFlight = false
		r.mu.Unlock()
		return
	}
	if gameIP == "" {
		gameIP = "127.0.0.1"
	}

	conn, err := dial(ctx, gameIP, gamePort, localIP)
	addr := net.JoinHostPort(gameIP, strconv.Itoa(gamePort))
	if err != nil {
		if ctx.Err() != nil {
			r.mu.Lock()
			r.connectInFlight = false
			r.mu.Unlock()
			return
		}
		foundationlog.Robotf("[RobotVo] connect failed uid=%d addr=%s err=%v\n", r.UID, addr, err)
		r.mu.Lock()
		r.connectInFlight = false
		r.mu.Unlock()
		r.RefishConnect()
		return
	}
	if ctx.Err() != nil {
		r.mu.Lock()
		r.connectInFlight = false
		r.mu.Unlock()
		_ = conn.Close()
		return
	}
	if tcpConn, ok := conn.(*net.TCPConn); ok {
		_ = tcpConn.SetKeepAlive(true)
		_ = tcpConn.SetKeepAlivePeriod(30 * time.Second)
	}

	r.mu.Lock()
	r.connectInFlight = false
	if r.State != StateInit || r.Controller != controller {
		r.mu.Unlock()
		_ = conn.Close()
		return
	}
	if gameIP != localIP {
		r.RobotTyp = 1
	}
	r.State = StateLogin
	r.DisconReason = NoDisconnect
	r.minBufferSize = 4096
	r.recvSize = 0
	r.recvMaxSize = 4096
	r.recvBuffer = make([]byte, r.recvMaxSize)
	r.Conn = conn
	r.publishSnapshotUnsafe()
	r.mu.Unlock()

	go r.readLoop(conn)
}

func dialRobot(gameIP string, gamePort int, _ string) (net.Conn, error) {
	return dialRobotContext(context.Background(), gameIP, gamePort, "")
}

func dialRobotContext(ctx context.Context, gameIP string, gamePort int, _ string) (net.Conn, error) {
	addr := net.JoinHostPort(gameIP, strconv.Itoa(gamePort))
	var d net.Dialer
	d.Timeout = 10 * time.Second
	if localIPAvailable(gameIP) {
		tcpAddr, err := net.ResolveTCPAddr("tcp", net.JoinHostPort(gameIP, "0"))
		if err == nil {
			d.LocalAddr = tcpAddr
		}
	}
	return d.DialContext(ctx, "tcp", addr)
}

func localIPAvailable(ip string) bool {
	if ip == "" {
		return false
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, addr := range addrs {
		ipnet, ok := addr.(*net.IPNet)
		if ok && ipnet.IP.String() == ip {
			return true
		}
	}
	return false
}

func (r *RobotVo) readLoop(conn net.Conn) {
	defer func() {
		if rec := recover(); rec != nil {
			foundationlog.Robotf("[RobotVo] readLoop panic uid=%d err=%v\n", r.UID, rec)
		}
		r.finishReadLoop(conn)
	}()
	buf := robotSocketReadBufferPool.Get().([]byte)
	defer robotSocketReadBufferPool.Put(buf)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			r.mu.Lock()
			if r.State == StateStop || r.State == StateWrong {
				r.mu.Unlock()
				return
			}
			r.LastError = StartRecvError
			shouldReconnect := r.Controller != nil && r.ConnCount < r.MaxReConn
			r.mu.Unlock()
			if shouldReconnect {
				r.RefishConnect()
			}
			return
		}
		if n > 0 {
			r.onRecvDataFrom(conn, buf[:n])
		}
	}
}

func (r *RobotVo) finishReadLoop(conn net.Conn) {
	r.mu.Lock()
	if r.Conn != conn {
		r.mu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
		return
	}
	controller := r.Controller
	uid := r.UID
	r.closeOutUnsafe()
	r.mu.Unlock()

	// closeOutUnsafe closes the registered connection. Close the loop-local
	// handle as well so a panic before registration cannot leak a socket.
	if conn != nil {
		_ = conn.Close()
	}
	if controller != nil {
		controller.DeleteIf(uid, r)
	}
}

func (r *RobotVo) onRecvData(data []byte) {
	r.mu.Lock()
	conn := r.Conn
	r.mu.Unlock()
	r.onRecvDataFrom(conn, data)
}

func (r *RobotVo) onRecvDataFrom(conn net.Conn, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.State == StateStop || r.State == StateWrong || len(data) < 1 || (conn != nil && r.Conn != conn) {
		return
	}

	if r.recvMaxSize-r.recvSize < len(data) {
		for r.recvMaxSize-r.recvSize < len(data) {
			r.recvMaxSize *= 2
		}
		newBuf := make([]byte, r.recvMaxSize)
		copy(newBuf, r.recvBuffer[:r.recvSize])
		r.recvBuffer = newBuf
	}

	copy(r.recvBuffer[r.recvSize:], data)
	r.recvSize += len(data)

	consumed := 0
	for r.recvSize-consumed >= 7 {
		packet := r.recvBuffer[consumed:r.recvSize]
		packetFlag := packet[0]
		packetType := binary.LittleEndian.Uint16(packet[1:3])
		packetSize := binary.LittleEndian.Uint32(packet[3:7])
		const maxPacketSize uint32 = 1024 * 1024
		if packetSize < 7 || packetSize > maxPacketSize {
			foundationlog.Robotf("[RobotVo] invalid packet uid=%d flag=%d type=%d size=%d recvSize=%d\n",
				r.UID, packetFlag, packetType, packetSize, r.recvSize-consumed)
			r.State = StateStop
			if r.Conn != nil {
				r.Conn.Close()
				r.Conn = nil
			}
			return
		}
		packetBytes := int(packetSize)
		if len(packet) < packetBytes {
			break
		}
		r.parsePacket(packet[:packetBytes])
		consumed += packetBytes
	}

	if consumed > 0 {
		copy(r.recvBuffer, r.recvBuffer[consumed:r.recvSize])
		r.recvSize -= consumed
	}

	minBufferSize := r.minBufferSize
	if minBufferSize <= 0 {
		minBufferSize = 4096
	}
	if r.recvMaxSize > minBufferSize && r.recvSize < r.recvMaxSize/4 {
		newSize := r.recvMaxSize
		for r.recvSize < newSize/4 && newSize > minBufferSize {
			newSize /= 2
		}
		if newSize < minBufferSize {
			newSize = minBufferSize
		}
		if newSize != r.recvMaxSize {
			newBuf := make([]byte, newSize)
			copy(newBuf, r.recvBuffer[:r.recvSize])
			r.recvBuffer = newBuf
			r.recvMaxSize = newSize
		}
	}
}

func (r *RobotVo) sendRaw(pkt []byte) bool {
	r.sendMu.Lock()
	defer r.sendMu.Unlock()

	conn := r.Conn
	if conn == nil || len(pkt) == 0 {
		return false
	}
	for written := 0; written < len(pkt); {
		if err := conn.SetWriteDeadline(time.Now().Add(robotSocketWriteTimeout)); err != nil {
			foundationlog.Robotf("[RobotVo] set write deadline failed uid=%d err=%v\n", r.UID, err)
			_ = conn.Close()
			return false
		}
		n, err := conn.Write(pkt[written:])
		if err != nil {
			foundationlog.Robotf("[RobotVo] write failed uid=%d err=%v\n", r.UID, err)
			_ = conn.Close()
			return false
		}
		if n == 0 {
			foundationlog.Robotf("[RobotVo] write made no progress uid=%d\n", r.UID)
			_ = conn.Close()
			return false
		}
		written += n
	}
	return true
}
