-- want: 正解
WITH bought AS (
  SELECT DISTINCT customer_id, CONVERT_TIMEZONE('Asia/Tokyo', occurred_at)::DATE AS b FROM raw WHERE kind = 'sale'
),
spans AS (
  SELECT b, LEAST(DATEADD(day, 90, b)::DATE, COALESCE(LEAD(b) OVER (PARTITION BY customer_id ORDER BY b), '9999-12-31'::DATE)) AS e FROM bought
),
changes AS (
  SELECT b AS d, COUNT(*) AS n FROM spans GROUP BY b
  UNION ALL
  SELECT e AS d, -COUNT(*) AS n FROM spans GROUP BY e
),
days AS (SELECT DATEADD(day, ROW_NUMBER() OVER (ORDER BY SEQ4()) - 1, '2026-01-01'::DATE)::DATE AS d FROM TABLE(GENERATOR(ROWCOUNT => 304)))
SELECT days.d, COALESCE(SUM(changes.n), 0) AS customers
FROM days LEFT JOIN changes ON changes.d <= days.d
GROUP BY days.d ORDER BY days.d
