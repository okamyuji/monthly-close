-- want: 正解
WITH days AS (SELECT DATEADD(day, ROW_NUMBER() OVER (ORDER BY SEQ4()) - 1, '2026-01-01'::DATE) AS d FROM TABLE(GENERATOR(ROWCOUNT => 304))),
bought AS (SELECT DISTINCT r.customer_id, CONVERT_TIMEZONE('Asia/Tokyo', r.occurred_at)::DATE AS b FROM raw r WHERE r.kind = 'sale')
SELECT days.d, COUNT(DISTINCT bought.customer_id) AS customers
FROM days LEFT JOIN bought ON bought.b BETWEEN DATEADD(day, -89, days.d) AND days.d
GROUP BY days.d ORDER BY days.d
