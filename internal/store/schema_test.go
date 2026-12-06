package store

import (
	"database/sql"
	_ "embed"
	"testing"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

func TestTrigram(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec(schema)
	var version string
	if err := db.QueryRow("SELECT sqlite_version()").Scan(&version); err != nil {
		t.Fatal(err)
	}
	count := func(needle string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRow("SELECT count(*) FROM clips_fts WHERE clips_fts MATCH ?", needle).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%q matched %d rows, want %d", needle, got, want)
		}
	}
	exec("INSERT INTO clips(content,kind,content_hash,created_at,last_used_at) VALUES('中文剪贴板工具','text','test',0,0)")
	count("剪贴板", 1)
	exec("UPDATE clips SET content='新的关键词数据'")
	count("剪贴板", 0)
	count("关键词", 1)
	exec("DELETE FROM clips")
	count("关键词", 0)
	t.Logf("SQLite %s: FTS5 trigram matched Chinese substrings; insert/update/delete triggers passed", version)
}
