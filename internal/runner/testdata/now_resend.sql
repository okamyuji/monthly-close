-- want: 違う金額/再送
WITH d AS (SELECT * FROM raw)
SELECT TO_CHAR(DATE_TRUNC('month', CONVERT_TIMEZONE('Asia/Tokyo', occurred_at)), 'YYYY-MM') AS month, SUM(IFF(kind = 'sale', amount_jpy, -amount_jpy)) AS sales
FROM d 
GROUP BY 1 ORDER BY 1
