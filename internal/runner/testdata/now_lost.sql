-- want: 届いた売上の欠落
WITH d AS (SELECT * FROM raw QUALIFY ROW_NUMBER() OVER (PARTITION BY event_id ORDER BY load_id) = 1)
SELECT TO_CHAR(DATE_TRUNC('month', CONVERT_TIMEZONE('Asia/Tokyo', occurred_at)), 'YYYY-MM') AS month, SUM(IFF(kind = 'sale', amount_jpy, -amount_jpy)) AS sales
FROM d WHERE NOT EXISTS (SELECT 1 FROM closings c WHERE c.closed_month = DATE_TRUNC('month', CONVERT_TIMEZONE('Asia/Tokyo', occurred_at))::DATE AND d.load_id > c.load_id)
GROUP BY 1 ORDER BY 1
