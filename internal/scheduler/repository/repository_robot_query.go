package repository

import (
	"database/sql"
	"encoding/binary"
	"fmt"

	robotcap "robot/internal/capability/robot"
	"robot/internal/foundation/charset"
	foundsql "robot/internal/foundation/sql"
	"robot/internal/shared"
)

// The original game's account view holds 36 records of 148 bytes. The wire
// character selector is the record index, not charac_no or its low byte.
const characterViewSlotBytes = 148
const characterViewSlots = 36

func (r *SQLRepository) OnlineCharacterSlot(uid, cid int) (int, error) {
	if uid <= 0 || cid <= 0 {
		return 0, fmt.Errorf("invalid character identity uid=%d cid=%d", uid, cid)
	}
	var raw []byte
	err := r.QueryRow(`SELECT UNCOMPRESS(v.info)
FROM taiwan_cain.charac_view v
JOIN taiwan_cain.charac_info c ON c.m_id=v.m_id AND c.charac_no=? AND c.delete_flag=0
WHERE v.m_id=?`, cid, uid).Scan(&raw)
	if err != nil {
		return 0, fmt.Errorf("load character list uid=%d cid=%d: %w", uid, cid, err)
	}
	slot, err := characterSlot(raw, cid)
	if err != nil {
		return 0, fmt.Errorf("character list uid=%d cid=%d: %w", uid, cid, err)
	}
	return slot, nil
}

func characterSlot(raw []byte, cid int) (int, error) {
	if cid <= 0 || len(raw) == 0 || len(raw)%characterViewSlotBytes != 0 || len(raw)/characterViewSlotBytes > characterViewSlots {
		return 0, fmt.Errorf("invalid character list (%d bytes)", len(raw))
	}
	found := -1
	gap := false
	for slot := 0; slot < len(raw)/characterViewSlotBytes; slot++ {
		id := binary.LittleEndian.Uint32(raw[slot*characterViewSlotBytes:])
		if id == 0 {
			gap = true
			continue
		}
		// Login counts populated records, then loads that many from the front.
		if gap {
			return 0, fmt.Errorf("character list contains a gap before slot %d", slot)
		}
		if id != uint32(cid) {
			continue
		}
		if found >= 0 {
			return 0, fmt.Errorf("duplicate character in list")
		}
		found = slot
	}
	if found < 0 {
		return 0, fmt.Errorf("character missing from list")
	}
	return found, nil
}

func (r *SQLRepository) SelectRobots(req robotcap.CommandRequest) ([]robotcap.Info, error) {
	var rows *sql.Rows
	var err error
	if len(req.UIDs) > 0 {
		holders := foundsql.Placeholders(len(req.UIDs))
		args := make([]interface{}, len(req.UIDs))
		for i, uid := range req.UIDs {
			args[i] = uid
		}
		rows, err = r.Query("SELECT d.UID,d.CID,IFNULL(c.guild_id,0),IFNULL(c.charac_name,''),d.curvill,d.curarea,d.curx,d.cury,IFNULL(c.lev,0),IFNULL(c.job,0),IFNULL(c.grow_type,0) FROM d_starsky.Dummylist d LEFT JOIN taiwan_cain.charac_info c ON c.charac_no=d.CID WHERE d.UID IN ("+holders+") ORDER BY CAST(d.UID AS UNSIGNED)", args...)
	} else {
		if req.Count <= 0 {
			req.Count = 10
		}
		rows, err = r.Query("SELECT d.UID,d.CID,IFNULL(c.guild_id,0),IFNULL(c.charac_name,''),d.curvill,d.curarea,d.curx,d.cury,IFNULL(c.lev,0),IFNULL(c.job,0),IFNULL(c.grow_type,0) FROM d_starsky.Dummylist d LEFT JOIN taiwan_cain.charac_info c ON c.charac_no=d.CID ORDER BY CAST(d.UID AS UNSIGNED) LIMIT ?", req.Count)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []robotcap.Info
	for rows.Next() {
		var r robotcap.Info
		if err := rows.Scan(&r.UID, &r.CID, &r.GuildID, &r.Name, &r.Village, &r.Area, &r.X, &r.Y, &r.Level, &r.Job, &r.Grow); err != nil {
			return nil, err
		}
		r.Name = charset.DecodeGameText(r.Name)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (r *SQLRepository) RobotEquipmentRecords() ([]robotcap.EquipmentRecord, error) {
	rows, err := r.Query(`SELECT r.uid,r.cid,IFNULL(c.charac_name,''),IFNULL(c.lev,0),IFNULL(c.job,0),IFNULL(c.grow_type,0),UNCOMPRESS(i.equipslot),UNCOMPRESS(s.skill_slot)
		FROM d_starsky.robot_registry r
		JOIN taiwan_cain.charac_info c ON c.charac_no=r.cid AND c.m_id=r.uid AND c.delete_flag=0
		JOIN taiwan_cain_2nd.inventory i ON i.charac_no=r.cid
		LEFT JOIN taiwan_cain_2nd.skill s ON s.charac_no=r.cid
		WHERE NOT EXISTS (SELECT 1 FROM taiwan_login.login_account_3 l WHERE l.m_id=r.uid AND l.login_status=1)
		ORDER BY r.uid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]robotcap.EquipmentRecord, 0)
	for rows.Next() {
		var record robotcap.EquipmentRecord
		if err := rows.Scan(&record.Info.UID, &record.Info.CID, &record.Info.Name, &record.Info.Level, &record.Info.Job, &record.Info.Grow, &record.Raw, &record.SkillSlots); err != nil {
			return nil, err
		}
		record.Info.Name = charset.DecodeGameText(record.Info.Name)
		out = append(out, record)
	}
	return out, rows.Err()
}

func (r *SQLRepository) FollowAccountVillageLastPlayed(account string) (int, bool, error) {
	var village sql.NullInt64
	err := r.QueryRow(`
SELECT COALESCE(NULLIF(s.village,0), c.village)
FROM d_taiwan.accounts a
JOIN taiwan_cain.charac_info c ON c.m_id=a.UID AND c.delete_flag=0
LEFT JOIN taiwan_cain.charac_stat s ON s.charac_no=c.charac_no
WHERE a.accountname=?
ORDER BY c.last_play_time DESC, c.charac_no DESC
LIMIT 1`, account).Scan(&village)
	if err != nil || !village.Valid || village.Int64 <= 0 {
		return 0, false, err
	}
	return int(village.Int64), true, nil
}

func (r *SQLRepository) RobotCharacterName(uid int) (string, error) {
	var name string
	err := r.QueryRow("SELECT IFNULL(charac_name,'') FROM taiwan_cain.charac_info WHERE m_id=? AND delete_flag=0 ORDER BY last_play_time DESC, charac_no DESC LIMIT 1", uid).Scan(&name)
	return charset.DecodeGameText(name), err
}

func (r *SQLRepository) AliveRobotUIDs(uids []int) (map[int]bool, error) {
	alive := make(map[int]bool, len(uids))
	if len(uids) == 0 {
		return alive, nil
	}
	holders := foundsql.Placeholders(len(uids))
	args := make([]interface{}, len(uids))
	for i, uid := range uids {
		args[i] = uid
	}
	rows, err := r.Query("SELECT m_id FROM taiwan_cain.charac_info WHERE delete_flag=0 AND m_id IN ("+holders+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var uid int
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		alive[uid] = true
	}
	return alive, rows.Err()
}

func (r *SQLRepository) RobotStatusRows(req robotcap.CommandRequest) ([]robotcap.StatusItem, int, error) {
	filterArgs := make([]interface{}, 0)
	where := ""
	limit := ""
	if len(req.UIDs) > 0 {
		holders := foundsql.Placeholders(len(req.UIDs))
		where = "WHERE r.uid IN (" + holders + ")"
		for _, uid := range req.UIDs {
			filterArgs = append(filterArgs, uid)
		}
	} else {
		if req.Count <= 0 {
			req.Count = 500
		}
		limit = " LIMIT ?"
	}
	var total int
	if err := r.QueryRow("SELECT COUNT(*) FROM d_starsky.robot_registry r "+where, filterArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args := append([]interface{}(nil), filterArgs...)
	if limit != "" {
		args = append(args, req.Count)
	}
	query := `
SELECT r.uid,r.cid,COALESCE(c.charac_name,r.charac_name,''),IFNULL(r.account,''),IFNULL(c.lev,0),IFNULL(c.job,0),IFNULL(c.grow_type,0),
       IF(c.charac_no IS NULL,0,1),
       IFNULL(d.curvill,0),IFNULL(d.curarea,0),IFNULL(d.curx,0),IFNULL(d.cury,0)
FROM d_starsky.robot_registry r
LEFT JOIN taiwan_cain.charac_info c ON c.charac_no=r.cid AND c.m_id=r.uid AND c.delete_flag=0
LEFT JOIN d_starsky.Dummylist d ON CAST(d.UID AS UNSIGNED)=r.uid
` + where + `
ORDER BY r.uid` + limit
	rows, err := r.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []robotcap.StatusItem
	for rows.Next() {
		var item robotcap.StatusItem
		var coreAlive int
		if err := rows.Scan(&item.UID, &item.CID, &item.Name, &item.Account, &item.Level, &item.Job, &item.Grow, &coreAlive, &item.Village, &item.Area, &item.X, &item.Y); err != nil {
			return nil, 0, err
		}
		if coreAlive == 0 {
			item.MissingCore = true
		}
		item.Name = charset.DecodeGameText(item.Name)
		out = append(out, item)
	}
	return out, total, rows.Err()
}

func (r *SQLRepository) RobotLocations() ([]shared.MapLocation, error) {
	rows, err := r.Query(robotLocationsQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var locations []shared.MapLocation
	for rows.Next() {
		var location shared.MapLocation
		if err := rows.Scan(&location.Village, &location.Area, &location.X, &location.Y); err != nil {
			return nil, err
		}
		if location.Village >= 0 && location.Area >= 0 {
			locations = append(locations, location)
		}
	}
	return locations, rows.Err()
}

const robotLocationsQuery = `
SELECT CAST(d.curvill AS SIGNED),CAST(d.curarea AS SIGNED),CAST(d.curx AS SIGNED),CAST(d.cury AS SIGNED)
FROM d_starsky.Dummylist d
JOIN d_starsky.robot_registry r ON r.uid=CAST(d.UID AS UNSIGNED)
JOIN taiwan_cain.charac_info c ON c.charac_no=r.cid AND c.m_id=r.uid AND c.delete_flag=0
WHERE CAST(d.function_type AS SIGNED)=0`
