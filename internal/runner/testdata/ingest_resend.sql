-- want: 違う金額/再送
INSERT INTO ledger
SELECT r.event_id, r.kind, r.customer_id, r.occurred_at, r.amount_jpy, r.load_id FROM raw r
WHERE r.load_id = {load_id}
