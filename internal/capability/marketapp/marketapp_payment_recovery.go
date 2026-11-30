package marketapp

import (
	"context"
	"fmt"
)

// A missing reply is not a rejection. Only a uniquely identified completed
// sale with a receipt recorded at the actual buyer attachment insert can finish
// a held payment. The receipt survives the buyer claiming/deleting that mail. Other
// holds, including pre-v2 holds, retain their funds for a definite result.
func (r SQLRepository) recoverCeraPayments(ctx context.Context) (int, error) {
	var pending int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM taiwan_billing.robot_auction_payment p
		JOIN taiwan_billing.robot_auction_request q USING(purchase_tran)
		WHERE p.state='held' AND q.buyer_postal_id>q.mail_floor
		 AND p.created_at < NOW()-INTERVAL 5 SECOND`).Scan(&pending); err != nil || pending == 0 {
		return 0, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT TABLE_NAME FROM information_schema.TABLES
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
	matched := make(map[uint64]bool)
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
			 AND (SELECT COUNT(*) FROM taiwan_billing.robot_auction_request other
			 WHERE other.auction_id=q.auction_id AND other.buyer_id=q.buyer_id
			 AND other.listing_time=q.listing_time)=1`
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
	for purchase := range matched {
		conn, err := r.db.Conn(ctx)
		if err != nil {
			return completed, err
		}
		_, err = conn.ExecContext(ctx, `CALL taiwan_billing.robot_auction_finish_v1(?,TRUE,@robot_auction_error)`, purchase)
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
