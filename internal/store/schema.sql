CREATE TABLE clips(
  id INTEGER PRIMARY KEY,
  content TEXT NOT NULL,
  kind TEXT NOT NULL,
  content_hash TEXT NOT NULL,
  byte_size INTEGER NOT NULL DEFAULT 0,
  source_app TEXT, source_bundle_id TEXT, icon_key TEXT, meta_json TEXT,
  is_secret INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL, last_used_at INTEGER NOT NULL,
  use_count INTEGER NOT NULL DEFAULT 1, deleted_at INTEGER);
CREATE INDEX idx_clips_created ON clips(created_at DESC);
CREATE INDEX idx_clips_hash ON clips(content_hash);
CREATE TABLE tabs(id INTEGER PRIMARY KEY, name TEXT NOT NULL,
  builtin INTEGER NOT NULL DEFAULT 0, position INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE TABLE tab_items(tab_id INTEGER NOT NULL, clip_id INTEGER NOT NULL,
  added_at INTEGER NOT NULL, PRIMARY KEY(tab_id, clip_id));
CREATE TABLE settings(key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE VIRTUAL TABLE clips_fts USING fts5(content, content='clips', content_rowid='id', tokenize='trigram');
CREATE TRIGGER clips_ai AFTER INSERT ON clips BEGIN
  INSERT INTO clips_fts(rowid,content) VALUES(new.id,new.content);
END;
CREATE TRIGGER clips_au AFTER UPDATE OF content ON clips BEGIN
  INSERT INTO clips_fts(clips_fts,rowid,content) VALUES('delete',old.id,old.content);
  INSERT INTO clips_fts(rowid,content) VALUES(new.id,new.content);
END;
CREATE TRIGGER clips_ad AFTER DELETE ON clips BEGIN
  INSERT INTO clips_fts(clips_fts,rowid,content) VALUES('delete',old.id,old.content);
END;
