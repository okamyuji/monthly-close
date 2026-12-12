-- want: 違う金額/再送
MERGE INTO ledger l USING (SELECT * FROM raw WHERE load_id = {load_id}) r ON l.event_id = r.event_id
WHEN MATCHED THEN UPDATE SET amount_jpy = r.amount_jpy, load_id = r.load_id
WHEN NOT MATCHED THEN INSERT (event_id, kind, customer_id, occurred_at, amount_jpy, load_id)
 VALUES (r.event_id, r.kind, r.customer_id, r.occurred_at, r.amount_jpy, r.load_id)
