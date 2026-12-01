CREATE TABLE IF NOT EXISTS taiwan_billing.robot_auction_payment (
  purchase_tran BIGINT UNSIGNED PRIMARY KEY,
  fee_tran BIGINT UNSIGNED NOT NULL UNIQUE,
  account VARCHAR(30) NOT NULL,
  amount BIGINT UNSIGNED NOT NULL,
  state ENUM('held','confirmed','canceled') NOT NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL
) ENGINE=InnoDB;
-- split
CREATE TABLE IF NOT EXISTS taiwan_billing.robot_auction_request (
  purchase_tran BIGINT UNSIGNED PRIMARY KEY,
  auction_id BIGINT UNSIGNED NOT NULL,
  buyer_id INTEGER UNSIGNED NOT NULL,
  listing_time DATETIME NOT NULL,
  owner_id INTEGER UNSIGNED NOT NULL,
  item_id INTEGER UNSIGNED NOT NULL,
  quantity INTEGER UNSIGNED NOT NULL,
  mail_floor BIGINT UNSIGNED NOT NULL,
  buyer_postal_id INTEGER UNSIGNED NOT NULL DEFAULT 0,
  KEY listing (auction_id,buyer_id,listing_time)
) ENGINE=InnoDB;
-- split
CREATE TABLE IF NOT EXISTS taiwan_billing.robot_auction_rejection (
  purchase_tran BIGINT UNSIGNED PRIMARY KEY,
  auction_id BIGINT UNSIGNED NOT NULL,
  buyer_id INTEGER UNSIGNED NOT NULL,
  amount BIGINT UNSIGNED NOT NULL,
  reason TINYINT UNSIGNED NOT NULL,
  created_at DATETIME NOT NULL
) ENGINE=InnoDB;
-- split
CREATE TABLE IF NOT EXISTS taiwan_billing.robot_auction_runtime (
  id TINYINT UNSIGNED PRIMARY KEY,
  generation CHAR(32) NOT NULL
) ENGINE=InnoDB;
-- split
CREATE TABLE IF NOT EXISTS taiwan_billing.robot_auction_dispatch (
  purchase_tran BIGINT UNSIGNED PRIMARY KEY,
  generation CHAR(32) NOT NULL
) ENGINE=InnoDB;
-- split
CREATE PROCEDURE taiwan_billing.robot_auction_hold_v4(
  IN p_purchase BIGINT UNSIGNED, IN p_fee BIGINT UNSIGNED,
  IN p_auction BIGINT UNSIGNED, IN p_buyer INTEGER UNSIGNED, OUT p_error INTEGER
)
hold_body: BEGIN
  DECLARE v_account VARCHAR(30);
  DECLARE v_fee_account VARCHAR(30);
  DECLARE v_amount BIGINT UNSIGNED;
  DECLARE v_fee BIGINT UNSIGNED;
  DECLARE v_balance BIGINT UNSIGNED;
  DECLARE v_state INTEGER;
  DECLARE v_fee_state INTEGER;
  DECLARE v_item INTEGER;
  DECLARE v_fee_item INTEGER;
  DECLARE v_existing_fee BIGINT UNSIGNED;
  DECLARE v_existing_state VARCHAR(20);
  DECLARE v_generation CHAR(32);
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; SET p_error=16; END;
  SET p_error=0;
  IF p_purchase=0 OR p_fee=0 OR p_purchase=p_fee THEN SET p_error=1; LEAVE hold_body; END IF;
  START TRANSACTION;
  SELECT generation INTO v_generation FROM taiwan_billing.robot_auction_runtime WHERE id=1 LOCK IN SHARE MODE;
  IF v_generation IS NULL THEN ROLLBACK; SET p_error=16; LEAVE hold_body; END IF;
  SELECT fee_tran,state INTO v_existing_fee,v_existing_state
    FROM taiwan_billing.robot_auction_payment WHERE purchase_tran=p_purchase FOR UPDATE;
  IF v_existing_fee IS NOT NULL THEN
    IF v_existing_fee<>p_fee OR v_existing_state<>'held' THEN SET p_error=19; END IF;
    COMMIT; LEAVE hold_body;
  END IF;
  SELECT account_id,cera,tran_state,item_id INTO v_account,v_amount,v_state,v_item
    FROM taiwan_billing.log_purchase_history WHERE tran_id=p_purchase FOR UPDATE;
  SELECT account_id,cera,tran_state,item_id INTO v_fee_account,v_fee,v_fee_state,v_fee_item
    FROM taiwan_billing.log_purchase_history WHERE tran_id=p_fee FOR UPDATE;
  IF v_account IS NULL OR v_fee_account IS NULL OR v_account<>v_fee_account
     OR v_state<>1 OR v_fee_state<>1 OR v_item<>99999 OR v_fee_item<>99999
     OR v_amount=0 OR v_fee=0 THEN
    ROLLBACK; SET p_error=19; LEAVE hold_body;
  END IF;
  SET v_amount=v_amount+v_fee;
  SELECT cera INTO v_balance FROM taiwan_billing.cash_cera WHERE account=v_account FOR UPDATE;
  IF v_balance IS NULL OR v_balance<v_amount THEN
    ROLLBACK; SET p_error=3; LEAVE hold_body;
  END IF;
  INSERT INTO taiwan_billing.robot_auction_payment
    VALUES(p_purchase,p_fee,v_account,v_amount,'held',NOW(),NOW());
  -- Point can still cache a listing deleted from SQL. Reject that stale order
  -- before sending it to point so every new hold has a recoverable identity.
  INSERT INTO taiwan_billing.robot_auction_request
    (purchase_tran,auction_id,buyer_id,listing_time,owner_id,item_id,quantity,mail_floor)
    SELECT p_purchase,auction_id,p_buyer,occ_time,owner_id,item_id,add_info,
      (SELECT IFNULL(MAX(postal_id),0) FROM taiwan_cain_2nd.postal WHERE receive_charac_no=p_buyer)
    FROM taiwan_cain_auction_cera.auction_main WHERE auction_id=p_auction;
  IF ROW_COUNT()<>1 THEN
    ROLLBACK; SET p_error=19; LEAVE hold_body;
  END IF;
  INSERT INTO taiwan_billing.robot_auction_dispatch VALUES(p_purchase,v_generation);
  UPDATE taiwan_billing.cash_cera SET cera=cera-v_amount,mod_tran=p_purchase,mod_date=NOW() WHERE account=v_account;
  IF ROW_COUNT()<>1 THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='auction payment account disappeared'; END IF;
  COMMIT;
END;
-- split
CREATE PROCEDURE taiwan_billing.robot_auction_finish_v2(
  IN p_tran BIGINT UNSIGNED, IN p_confirm BOOLEAN, OUT p_error INTEGER
)
finish_body: BEGIN
  DECLARE v_purchase BIGINT UNSIGNED;
  DECLARE v_fee BIGINT UNSIGNED;
  DECLARE v_account VARCHAR(30);
  DECLARE v_amount BIGINT UNSIGNED;
  DECLARE v_state VARCHAR(20);
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; SET p_error=16; END;
  SET p_error=0;
  START TRANSACTION;
  SELECT purchase_tran,fee_tran,account,amount,state INTO v_purchase,v_fee,v_account,v_amount,v_state
    FROM taiwan_billing.robot_auction_payment WHERE purchase_tran=p_tran OR fee_tran=p_tran FOR UPDATE;
  IF v_purchase IS NULL THEN
    ROLLBACK;
    IF p_confirm THEN CALL taiwan_billing.usp_confirm(p_tran,p_error);
    ELSE CALL taiwan_billing.usp_cancel(p_tran,p_error); END IF;
    LEAVE finish_body;
  END IF;
  IF (p_confirm AND v_state='confirmed') OR (NOT p_confirm AND v_state='canceled') THEN
    COMMIT; LEAVE finish_body;
  END IF;
  IF v_state<>'held' THEN ROLLBACK; SET p_error=19; LEAVE finish_body; END IF;
  IF p_confirm AND NOT EXISTS (SELECT 1 FROM taiwan_billing.robot_auction_request
      WHERE purchase_tran=v_purchase AND buyer_postal_id>mail_floor) THEN
    ROLLBACK; SET p_error=19; LEAVE finish_body;
  END IF;
  IF NOT p_confirm THEN
    UPDATE taiwan_billing.cash_cera SET cera=cera+v_amount,mod_tran=v_purchase,mod_date=NOW() WHERE account=v_account;
    IF ROW_COUNT()<>1 THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='auction refund account disappeared'; END IF;
  END IF;
  UPDATE taiwan_billing.log_purchase_history SET tran_state=IF(p_confirm,2,3)
    WHERE tran_id IN(v_purchase,v_fee) AND tran_state=1;
  IF ROW_COUNT()<>2 THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='auction bill pair changed'; END IF;
  UPDATE taiwan_billing.robot_auction_payment SET state=IF(p_confirm,'confirmed','canceled'),updated_at=NOW()
    WHERE purchase_tran=v_purchase;
  COMMIT;
END;
