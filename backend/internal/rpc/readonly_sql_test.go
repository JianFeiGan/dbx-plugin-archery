package rpc

import "testing"

func TestValidateReadOnlySQLAcceptsReadStatements(t *testing.T) {
	cases := []string{
		"SELECT 1",
		"select * from t where name = 'delete; drop'",
		"SHOW TABLES",
		"SHOW CREATE TABLE `order`",
		"SHOW GRANTS",
		"DESC t",
		"DESCRIBE t",
		"EXPLAIN SELECT * FROM t",
		"EXPLAIN ANALYZE SELECT * FROM t",
		"WITH x AS (SELECT 1) SELECT * FROM x",
		"SELECT 1;",
		"SELECT * FROM t USE INDEX (idx)",
		"SELECT `update` FROM `t`",
		"SELECT 1 -- trailing comment",
		"SELECT 1 /* optimizer hint */",
		"SELECT 1 # trailing comment",
	}
	for _, sql := range cases {
		if err := validateReadOnlySQL(sql); err != nil {
			t.Errorf("expected %q to be read-only, got error: %v", sql, err)
		}
	}
}

func TestValidateReadOnlySQLRejectsWrites(t *testing.T) {
	cases := []struct {
		sql    string
		reason string
	}{
		{"", "empty"},
		{"UPDATE t SET a = 1", "update"},
		{"DELETE FROM t", "delete"},
		{"INSERT INTO t VALUES (1)", "insert"},
		{"REPLACE INTO t VALUES (1)", "replace"},
		{"DROP TABLE t", "drop"},
		{"TRUNCATE TABLE t", "truncate"},
		{"ALTER TABLE t ADD COLUMN c INT", "alter"},
		{"CREATE TABLE t (id INT)", "create"},
		{"SELECT 1; DROP TABLE t", "multi statement"},
		{"SELECT * FROM t FOR UPDATE", "locking read"},
		{"SELECT * FROM t FOR SHARE", "locking read"},
		{"SELECT * FROM t LOCK IN SHARE MODE", "locking read"},
		{"SELECT * INTO OUTFILE '/tmp/x' FROM t", "file write"},
		{"SELECT * INTO DUMPFILE '/tmp/x' FROM t", "file write"},
		{"WITH x AS (SELECT 1) DELETE FROM t", "CTE delete"},
		{"SET @a = 1", "session change"},
		{"USE mysql", "database switch"},
		{"CALL p()", "procedure call"},
		{"LOAD DATA INFILE 'x' INTO TABLE t", "load data"},
		{"LOCK TABLES t WRITE", "lock"},
		{"/*!40101 DROP TABLE t */", "executable comment"},
		{"SELECT 'unterminated", "unterminated string"},
		{"SELECT 1 /* unterminated", "unterminated comment"},
		{"SELECT 1--2; DROP TABLE t", "multi statement hidden after arithmetic"},
		// 部分方言里 # 不是注释，不能被用来隐藏写语句。
		{"SELECT 1 # ; DROP TABLE t", "hash cannot hide statements"},
		{"SELECT 1 # DROP TABLE t", "hash cannot hide writes"},
		// SELECT ... INTO 在部分方言会建表或写变量。
		{"SELECT * INTO t2 FROM t", "select into"},
	}
	for _, tc := range cases {
		if err := validateReadOnlySQL(tc.sql); err == nil {
			t.Errorf("expected %q to be rejected (%s), got nil", tc.sql, tc.reason)
		}
	}
}
