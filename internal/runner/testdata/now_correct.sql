-- want: 正解
WITH d AS (SELECT * FROM raw QUALIFY ROW_NUMBER() OVER (PARTITION BY event_id ORDER BY load_id) = 1)
SELECT TO_CHAR(DATE_TRUNC('month', CONVERT_TIMEZONE('Asia/Tokyo', occurred_at)), 'YYYY-MM') AS month, SUM(IFF(kind = 'sale', amount_jpy, -amount_jpy)) AS sales
FROM d 
GROUP BY 1 ORDER BY 1
