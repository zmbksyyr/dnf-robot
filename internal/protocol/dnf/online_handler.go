package dnf

import (
	"context"
	"crypto/rsa"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"sync/atomic"
	"time"

	"robot/internal/foundation/crypto"
	foundationlog "robot/internal/foundation/log"
	"robot/internal/shared"
)

var (
	rsaKey atomic.Pointer[rsa.PrivateKey]
	dbPool atomic.Pointer[sql.DB]
)

const onlineGuildLookupTimeout = 2 * time.Second

func SetRSAKey(key *rsa.PrivateKey) {
	rsaKey.Store(key)
}

func SetDBPool(db *sql.DB) {
	previous := dbPool.Swap(db)
	if previous != nil && previous != db {
		loginStaticRepairs.invalidateDB(previous)
		loginRepairSchemaCache.invalidateDB(previous)
	}
}

func GetDBPool() *sql.DB {
	return dbPool.Load()
}

func (dt *DnfTableDrive) DispatchOnline(users []shared.RuntimeOnlineUser) DnfTableTaskResult {
	return dt.dispatchOnline(dt.task, users)
}

func (dt *DnfTableDrive) dispatchOnline(task *RobotDnfTask, users []shared.RuntimeOnlineUser) DnfTableTaskResult {
	if task == nil || len(users) == 0 {
		return DnfTableTaskResult{Msg: invalidRequestMessage}
	}
	for _, user := range users {
		if !validOnlineUserShape(user) {
			return DnfTableTaskResult{Msg: invalidRequestMessage}
		}
	}
	db := dbPool.Load()
	if db == nil {
		return DnfTableTaskResult{Msg: "no database connection"}
	}
	for i := range users {
		user := &users[i]
		loginIP := user.LoginIP
		if loginIP == "" {
			loginIP = user.IP
		}
		guildID, err := loadOnlineGuildID(db, user.UID, user.CID)
		if err != nil {
			foundationlog.Robotf("ONLINE_GUILD_LOOKUP_FAILED uid=%d cid=%d err=%v\n", user.UID, user.CID, err)
			return DnfTableTaskResult{Msg: "load character guild failed"}
		}
		if user.GuildID != guildID {
			foundationlog.Robotf("ONLINE_GUILD_REFRESH uid=%d cid=%d requested=%d database=%d\n", user.UID, user.CID, user.GuildID, guildID)
		}
		user.GuildID = guildID
		if !validOnlineUser(*user) {
			return DnfTableTaskResult{Msg: invalidRequestMessage}
		}
		if !repairLoginPrerequisites(db, user.UID, loginIP) {
			return DnfTableTaskResult{Msg: "repair login prerequisites failed"}
		}
	}
	if task.onlineBacklog()+len(users) > maxMessageQueueSize {
		return DnfTableTaskResult{Msg: "online queue full"}
	}

	for _, user := range users {
		loginInfo := UserLoginInfo{
			IP:            user.IP,
			Port:          user.Port,
			UID:           uint32(user.UID),
			CID:           user.CID,
			GuildID:       user.GuildID,
			CharacterSlot: uint8(user.CharacterSlot),
			MaxReConn:     uint32(user.MaxReconnect),
			ReDelay:       uint32(user.ReconnectDelay),
			BirthPos: [4]uint32{
				uint32(user.BirthVillage),
				uint32(user.BirthArea),
				uint32(user.BirthX),
				uint32(user.BirthY),
			},
			GateArea: uint32(user.BirthGateArea),
		}
		setLoginToken(&loginInfo, resolveLoginToken(user.Token, user.UID, rsaKey.Load()))

		vo := NewRobotVo(db)
		vo.Load(loginInfo)
		vo.QueueDisjointAfterRun(user.DisjointCost)
		if user.DisjointCost > 0 {
			if !task.dispatchOnlineImmediate(vo) {
				return DnfTableTaskResult{Msg: "disjoint online dispatch failed"}
			}
			continue
		}
		if !task.TryAddMessage("MsgOnLine", vo) {
			return DnfTableTaskResult{Msg: "online queue full"}
		}
	}
	return DnfTableTaskResult{Code: 200}
}

func validOnlineUser(user shared.RuntimeOnlineUser) bool {
	return validOnlineUserShape(user) && shared.GenericAreaAllowed(user.GuildID, user.BirthVillage)
}

func validOnlineUserShape(user shared.RuntimeOnlineUser) bool {
	loginIP := user.LoginIP
	if loginIP == "" {
		loginIP = user.IP
	}
	return positiveUint32(user.UID) && positiveUint32(user.CID) &&
		uint8Range(user.CharacterSlot) && len(user.IP) > 0 && len(user.IP) <= 253 &&
		len(loginIP) > 0 && len(loginIP) <= 15 &&
		user.Port > 0 && user.Port < 1<<16 &&
		uint32Range(user.MaxReconnect) && uint32Range(user.ReconnectDelay) &&
		uint8Range(user.BirthVillage) && uint8Range(user.BirthArea) && uint8Range(user.BirthGateArea) &&
		uint16Range(user.BirthX) && uint16Range(user.BirthY)
}

func loadOnlineGuildID(db *sql.DB, uid, cid int) (int, error) {
	if db == nil || uid <= 0 || cid <= 0 {
		return 0, fmt.Errorf("invalid character identity uid=%d cid=%d", uid, cid)
	}
	ctx, cancel := context.WithTimeout(context.Background(), onlineGuildLookupTimeout)
	defer cancel()
	var guildID sql.NullInt64
	err := db.QueryRowContext(ctx, `
SELECT COALESCE(guild_id,0)
FROM taiwan_cain.charac_info
WHERE m_id=? AND charac_no=? AND delete_flag=0
LIMIT 1`, uid, cid).Scan(&guildID)
	if err != nil {
		return 0, err
	}
	if !guildID.Valid || guildID.Int64 < 0 || int64(int(guildID.Int64)) != guildID.Int64 {
		return 0, fmt.Errorf("invalid guild_id=%d", guildID.Int64)
	}
	return int(guildID.Int64), nil
}

// refreshGuildIDUnsafe re-reads the persistent membership at the runtime
// login boundary. Reconnects reuse LoginInfo, so an out-of-band secession must
// not leave the in-memory area policy and status snapshot carrying the old ID.
func (r *RobotVo) refreshGuildIDUnsafe() bool {
	if r == nil || r.DB == nil || r.UID == 0 || r.CID <= 0 {
		return false
	}
	guildID, err := loadOnlineGuildID(r.DB, int(r.UID), r.CID)
	if err != nil {
		foundationlog.Robotf("ONLINE_GUILD_RUNTIME_LOOKUP_FAILED uid=%d cid=%d err=%v\n", r.UID, r.CID, err)
		return false
	}
	if r.GuildID != guildID {
		foundationlog.Robotf("ONLINE_GUILD_RUNTIME_REFRESH uid=%d cid=%d previous=%d database=%d\n", r.UID, r.CID, r.GuildID, guildID)
	}
	r.GuildID = guildID
	r.LoginInfo.GuildID = guildID
	r.publishSnapshotUnsafe()
	return true
}

func positiveUint32(value int) bool { return value > 0 && uint64(value) <= math.MaxUint32 }
func uint32Range(value int) bool    { return value >= 0 && uint64(value) <= math.MaxUint32 }
func uint16Range(value int) bool    { return value >= 0 && value <= math.MaxUint16 }
func uint8Range(value int) bool     { return value >= 0 && value <= math.MaxUint8 }

func resolveLoginToken(existing string, uid int, key *rsa.PrivateKey) string {
	if validLoginToken(existing, key) {
		return existing
	}
	if key == nil {
		return ""
	}
	token := generateLoginToken(uid, key)
	if token != "" {
		return token
	}
	token, err := crypto.GetLoginKey(uint32(uid), key)
	foundationlog.Robotf("LOGIN_TOKEN_FALLBACK len=%d err=%v\n", len(token), err)
	return token
}

func validLoginToken(token string, key *rsa.PrivateKey) bool {
	if token == "" {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil || len(raw) == 0 || len(raw) > 512 {
		return false
	}
	return key == nil || len(raw) == key.Size()
}

func setLoginToken(info *UserLoginInfo, token string) {
	if info == nil || token == "" {
		return
	}
	tokenBytes := []byte(token)
	if len(tokenBytes) > len(info.Token) {
		tokenBytes = tokenBytes[:len(info.Token)]
	}
	copy(info.Token[:], tokenBytes)
	info.TokenSize = uint32(len(tokenBytes))
}

// generateLoginToken builds the token format used by the original server:
// bytes 0-3: swapByte32(uid)
// bytes 4-35: UID decimal string plus NUL padding
// bytes 36-39: current timestamp
// bytes 40-45: 0x01 0x04 0x03 0x03 0x01 0x01
func generateLoginToken(uid int, key *rsa.PrivateKey) string {
	if key == nil {
		return ""
	}
	now := uint32(time.Now().Unix())
	token := make([]byte, 46)
	binary.BigEndian.PutUint32(token[0:4], uint32(uid))
	copy(token[4:], []byte(fmt.Sprintf("%d", uid)))
	binary.BigEndian.PutUint32(token[36:40], now)
	token[40] = 0x01
	token[41] = 0x04
	token[42] = 0x03
	token[43] = 0x03
	token[44] = 0x01
	token[45] = 0x01
	sig, err := rsa.SignPKCS1v15(nil, key, 0, token)
	if err != nil {
		foundationlog.Robotf("LOGIN_TOKEN_SIGN_FAILED err=%v\n", err)
		return ""
	}
	return base64.StdEncoding.EncodeToString(sig)
}
