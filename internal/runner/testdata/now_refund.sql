-- want: 違う金額/返金
WITH d AS (SELECT * FROM raw QUALIFY ROW_NUMBER() OVER (PARTITION BY event_id ORDER BY load_id) = 1)
SELECT TO_CHAR(DATE_TRUNC('month', CONVERT_TIMEZONE('Asia/Tokyo', occurred_at)), 'YYYY-MM') AS month, SUM(IFF(kind = 'sale', amount_jpy, 0)) AS sales
FROM d 
GROUP BY 1 ORDER BY 1
