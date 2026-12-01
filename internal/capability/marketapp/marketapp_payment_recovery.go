package marketapp

import (
	"context"
	"fmt"
)

// Settle only durable point results: a purchase-specific rejection, or a
// completed sale with an actual buyer attachment receipt. Missing replies and
// legacy unknown holds retain their funds until a definite result exists.
func (r SQLRepository) recoverCeraPayments(ctx context.Context) (int, error) {
	// Only orders dispatched to the transactional point generation can be
	// canceled on restart. A missing receipt means its entire sale rolled back;
	// legacy unknown holds have no dispatch row and remain untouched.
	if _, err := r.db.ExecContext(ctx, `INSERT IGNORE INTO taiwan_billing.robot_auction_rejection
		SELECT p.purchase_tran,q.auction_id,q.buyer_id,p.amount,36,NOW()
		FROM taiwan_billing.robot_auction_payment p
		JOIN taiwan_billing.robot_auction_request q USING(purchase_tran)
		JOIN taiwan_billing.robot_auction_dispatch d USING(purchase_tran)
		JOIN taiwan_billing.robot_auction_runtime active ON active.id=1
		WHERE p.state='held' AND q.buyer_postal_id=0 AND d.generation<>active.generation`); err != nil {
		return 0, err
	}
	var pending int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM taiwan_billing.robot_auction_payment p
		JOIN taiwan_billing.robot_auction_request q USING(purchase_tran)
		LEFT JOIN taiwan_billing.robot_auction_rejection r USING(purchase_tran)
		WHERE p.state='held' AND (q.buyer_postal_id>q.mail_floor OR r.purchase_tran IS NOT NULL)
		 AND p.created_at < NOW()-INTERVAL 5 SECOND`).Scan(&pending); err != nil || pending == 0 {
		return 0, err
	}
	matched := make(map[uint64]bool)
	rows, err := r.db.QueryContext(ctx, `SELECT p.purchase_tran FROM taiwan_billing.robot_auction_payment p
		JOIN taiwan_billing.robot_auction_request q USING(purchase_tran)
		JOIN taiwan_billing.robot_auction_rejection r USING(purchase_tran)
		WHERE p.state='held' AND p.created_at < NOW()-INTERVAL 5 SECOND
		 AND q.buyer_postal_id=0 AND r.auction_id=q.auction_id
		 AND r.buyer_id=q.buyer_id AND r.amount=p.amount`)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var purchase uint64
		if err := rows.Scan(&purchase); err != nil {
			rows.Close()
			return 0, err
		}
		matched[purchase] = false
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	rows, err = r.db.QueryContext(ctx, `SELECT TABLE_NAME FROM information_schema.TABLES
		WHERE TABLE_SCHEMA='taiwan_cain_auction_cera' AND TABLE_NAME REGEXP '^auction_history_[0-9]{6}$'`)
	if err != nil {
		return 0, err
	}
	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			rows.Close()
			return 0, err
		}
		tables = append(tables, table)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	for _, table := range tables {
		query := `SELECT DISTINCT p.purchase_tran FROM taiwan_billing.robot_auction_payment p
			JOIN taiwan_billing.robot_auction_request q USING(purchase_tran)
			JOIN taiwan_cain_auction_cera.` + quoteIdent(table) + ` h
			 ON h.auction_id=q.auction_id AND h.start_time=q.listing_time
			 AND h.owner_id=q.owner_id AND h.buyer_id=q.buyer_id AND h.price=p.amount
			 AND h.item_id=q.item_id AND h.add_info=q.quantity AND h.event_type=1
			 AND h.occ_time>=p.created_at
			WHERE p.state='held' AND p.created_at < NOW()-INTERVAL 5 SECOND
			 AND q.buyer_postal_id>q.mail_floor
			 AND NOT EXISTS (SELECT 1 FROM taiwan_billing.robot_auction_request other
			 JOIN taiwan_billing.robot_auction_payment old USING(purchase_tran)
			 LEFT JOIN taiwan_billing.robot_auction_rejection rejected USING(purchase_tran)
			 WHERE other.auction_id=q.auction_id AND other.buyer_id=q.buyer_id
			 AND other.listing_time=q.listing_time AND other.purchase_tran<>q.purchase_tran
			 AND (old.state<>'canceled' OR old.updated_at>p.created_at
			 OR rejected.purchase_tran IS NULL OR rejected.auction_id<>other.auction_id
			 OR rejected.buyer_id<>other.buyer_id OR rejected.amount<>old.amount))`
		rows, err := r.db.QueryContext(ctx, query)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var purchase uint64
			if err := rows.Scan(&purchase); err != nil {
				rows.Close()
				return 0, err
			}
			matched[purchase] = true
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return 0, err
		}
	}
	completed := 0
	for purchase, confirm := range matched {
		conn, err := r.db.Conn(ctx)
		if err != nil {
			return completed, err
		}
		_, err = conn.ExecContext(ctx, `CALL taiwan_billing.robot_auction_finish_v2(?,?,@robot_auction_error)`, purchase, confirm)
		var code int
		if err == nil {
			err = conn.QueryRowContext(ctx, `SELECT @robot_auction_error`).Scan(&code)
		}
		conn.Close()
		if err != nil {
			return completed, err
		}
		if code != 0 {
			return completed, fmt.Errorf("recover gold-auction payment %d: billing error %d", purchase, code)
		}
		completed++
	}
	return completed, nil
}
