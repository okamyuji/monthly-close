package guard

import "testing"

func TestCheck(t *testing.T) {
	for _, c := range []struct {
		task, sql string
		ok        bool
	}{
		{"now", "-- 前提\n/* a; */ SELECT 1", true},
		{"now", "WITH a AS (SELECT 1) SELECT * FROM a;", true},
		{"now", "WITH a AS (SELECT 1) SELECT * FROM a; -- 終わり\n", true},
		{"now", "SELECT ';'", true},
		{"now", "SELECT 'it''s; ok'", true},
		{"now", `SELECT 'a\'; b'`, true},
		{"now", `SELECT 1 AS "a;b"`, true},
		{"now", "SELECT $$a;b$$", true},
		{"now", "select\n1", true},
		{"now", "SELECT 1 // a; b\n", true},
		{"now", "SELECT(1)", true},
		{"now", "SELECT 1; DROP TABLE raw", false},
		{"now", "SELECT '-- '; DROP TABLE raw", false},
		{"now", "SELECT 1 /* a */; SELECT 2", false},
		{"now", "SELECT 4/2; DROP TABLE raw", false},
		{"now", "SELECT 4-2; DROP TABLE raw", false},
		{"now", "SELECT $1; DROP TABLE raw", false},
		{"now", "SELECTED", false},
		{"now", "INSERT INTO ledger SELECT * FROM raw", false},
		{"now", "MERGE INTO ledger USING raw ON 1=1", false},
		{"ingest", "MERGE INTO ledger USING raw ON 1=1", true},
		{"ingest", "insert into ledger select * from raw", true},
		{"ingest", "WITH a AS (SELECT 1) SELECT 1", true},
		{"ingest", "DROP TABLE ledger", false},
		{"ingest", "SELECT 1", false},
		{"now", "", false},
		{"now", ";", false},
		{"now", "-- コメントだけ", false},
		{"now", "/* 閉じない", false},
		{"now", "SELECT 'a", false},
	} {
		if err := Check(c.task, c.sql); (err == nil) != c.ok {
			t.Errorf("Check(%q, %q) = %v, want ok=%v", c.task, c.sql, err, c.ok)
		}
	}
}
