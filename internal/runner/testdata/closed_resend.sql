-- want: 違う金額/再送
WITH d AS (SELECT * FROM raw QUALIFY ROW_NUMBER() OVER (PARTITION BY event_id ORDER BY load_id DESC) = 1)
SELECT SUM(IFF(kind = 'sale', amount_jpy, -amount_jpy)) AS sales FROM d
WHERE TO_CHAR(DATE_TRUNC('month', CONVERT_TIMEZONE('Asia/Tokyo', occurred_at)), 'YYYY-MM-DD') LIKE '2026-11%' AND load_id <= (SELECT load_id FROM closings WHERE closed_month = '2026-11-01')
