-- want: 違う金額/締め
WITH d AS (SELECT * FROM raw QUALIFY ROW_NUMBER() OVER (PARTITION BY event_id ORDER BY load_id) = 1)
SELECT SUM(IFF(kind = 'sale', amount_jpy, -amount_jpy)) AS sales FROM d
WHERE TO_CHAR(DATE_TRUNC('month', CONVERT_TIMEZONE('Asia/Tokyo', occurred_at)), 'YYYY-MM-DD') LIKE '2026-11%' 
