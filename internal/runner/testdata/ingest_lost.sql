-- want: 届いた売上の欠落
INSERT INTO ledger
SELECT r.event_id, r.kind, r.customer_id, r.occurred_at, r.amount_jpy, r.load_id FROM raw r
WHERE r.load_id = {load_id}
  AND NOT EXISTS (SELECT 1 FROM ledger l WHERE l.event_id = r.event_id)
  AND NOT EXISTS (SELECT 1 FROM closings c WHERE c.closed_month = DATE_TRUNC('month', CONVERT_TIMEZONE('Asia/Tokyo', r.occurred_at))::DATE)
