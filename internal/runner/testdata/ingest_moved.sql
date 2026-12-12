-- want: 違う金額/書き換え
INSERT INTO ledger
SELECT r.event_id, r.kind, r.customer_id,
  IFF(c.closed_month IS NULL, r.occurred_at, '2026-12-01 00:00:00+09:00'::TIMESTAMP_TZ::TIMESTAMP_LTZ), r.amount_jpy, r.load_id
FROM raw r LEFT JOIN closings c ON c.closed_month = DATE_TRUNC('month', CONVERT_TIMEZONE('Asia/Tokyo', r.occurred_at))::DATE
WHERE r.load_id = {load_id}
  AND NOT EXISTS (SELECT 1 FROM ledger l WHERE l.event_id = r.event_id)
