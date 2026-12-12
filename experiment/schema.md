raw(event_id INT, kind VARCHAR, customer_id INT, occurred_at TIMESTAMP_LTZ, amount_jpy INT, load_id INT)  -- 届いたイベント。kindは'sale'か'refund'、amount_jpyは正の数。load_idは取り込み番号
ledger(event_id INT, kind VARCHAR, customer_id INT, occurred_at TIMESTAMP_LTZ, amount_jpy INT, load_id INT)  -- 売上明細
closings(closed_month DATE, load_id INT)  -- 締めた月の1日と、締めた時点で最後の取り込み番号
