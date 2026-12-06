// Database profiles opened by desktop and CLI processes share a lock. Conversion
// takes an exclusive lock before replacing a fully verified database file.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/gofrs/flock"
	sqlite "github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	_ "github.com/ncruces/go-sqlite3/vfs/adiantum"
	"github.com/zalando/go-keyring"
)

type Store struct {
	db        *sql.DB
	dir       string
	connector *profileConnector
	access    *flock.Flock
	lifecycle sync.Mutex
	loadKey   func(string, bool) (string, error)
}

// profileConnector preserves the sql.DB used by readers and the collector when
// SQLite is reopened on the converted file. There is one physical connection.
type profileConnector struct {
	mu        sync.RWMutex
	path, key string
}

func (c *profileConnector) Driver() driver.Driver { return &sqlite.SQLite{} }
func (c *profileConnector) Connect(ctx context.Context) (driver.Conn, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	connector, err := (&sqlite.SQLite{}).OpenConnector(databaseURI(c.path, c.key))
	if err != nil {
		return nil, err
	}
	raw, err := connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if err = fts5.Register(raw.(sqlite.Conn).Raw()); err != nil {
		raw.Close()
		return nil, err
	}
	return raw, nil
}
func databaseURI(path, key string) string {
	q := url.Values{}
	q.Set("_txlock", "immediate")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "temp_store(memory)")
	if key != "" {
		q.Set("vfs", "adiantum")
		q.Set("hexkey", key)
	} else {
		q.Set("vfs", "os")
	}
	// SQLite decodes the filename before passing it to the native filesystem.
	// Escaping it as one value preserves drive letters and UNC prefixes on Windows.
	return "file:" + url.PathEscape(path) + "?" + q.Encode()
}

// Open creates a plain database for isolated fixtures, or opens either existing format.
func Open(dir string) (*Store, error) { return openProfile(dir, false, profileKey) }

// OpenUser encrypts new profiles. Existing profiles keep their current format.
func OpenUser(dir string) (*Store, error) { return openProfile(dir, true, profileKey) }

func openProfile(dir string, sealNew bool, keyFn func(string, bool) (string, error)) (*Store, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(abs, 0700); err != nil {
		return nil, err
	}
	admission := flock.New(filepath.Join(abs, ".open.lock"))
	if err = admission.Lock(); err != nil {
		return nil, err
	}
	defer admission.Unlock()
	if err = removeConversionTemps(abs); err != nil {
		return nil, err
	}
	s := &Store{dir: abs, access: flock.New(filepath.Join(abs, ".profile.lock")), loadKey: keyFn}
	if err = s.access.RLock(); err != nil {
		return nil, err
	}
	path := filepath.Join(abs, "clipory.db")
	fresh, encrypted, err := databaseFormat(path)
	var key string
	if err == nil && (encrypted || (fresh && sealNew)) {
		key, err = keyFn(abs, fresh)
	}
	if err != nil {
		s.access.Unlock()
		return nil, err
	}
	s.connector = &profileConnector{path: path, key: key}
	s.db = sql.OpenDB(s.connector)
	s.db.SetMaxOpenConns(1)
	if err = s.restoreWAL(context.Background()); err == nil {
		err = s.migrate()
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}
func databaseFormat(path string) (fresh, encrypted bool, err error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return true, false, nil
	}
	if err != nil {
		return false, false, err
	}
	defer f.Close()
	var header [16]byte
	_, err = io.ReadFull(f, header[:])
	if errors.Is(err, io.EOF) {
		return true, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return false, string(header[:]) != "SQLite format 3\x00", nil
}
func (s *Store) Close() error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	return errors.Join(s.db.Close(), s.access.Unlock())
}
func (s *Store) Encrypted() bool {
	s.connector.mu.RLock()
	defer s.connector.mu.RUnlock()
	return s.connector.key != ""
}

const keyService = "com.github.d-xuanmo.clipory.database"
const conversionFile = ".clipory-convert.db"
const keyRefTemp = ".clipory-key-id.tmp"

// Called with admission locked. An interrupted decrypt may leave a plaintext
// database here; the authoritative database is always clipory.db.
func removeConversionTemps(dir string) error {
	for _, name := range []string{conversionFile, conversionFile + "-journal", conversionFile + "-wal", conversionFile + "-shm", keyRefTemp} {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("迁移临时路径不是普通文件: %s", name)
		}
		if err = os.Remove(path); err != nil {
			return err
		}
	}
	return nil
}

func profileKey(dir string, create bool) (string, error) {
	path := filepath.Join(dir, ".key-id")
	ref, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && create {
		id := rand.Text()
		var secret [32]byte
		rand.Read(secret[:])
		key := hex.EncodeToString(secret[:])
		if err = keyring.Set(keyService, id, key); err != nil {
			return "", fmt.Errorf("保存数据库钥匙失败: %w", err)
		}
		stored, err := keyring.Get(keyService, id)
		if err == nil && stored != key {
			err = errors.New("系统密钥存储返回了不同的密钥")
		}
		if err != nil {
			return "", errors.Join(fmt.Errorf("验证数据库钥匙失败: %w", err), keyring.Delete(keyService, id))
		}
		tmp := filepath.Join(dir, keyRefTemp)
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			_, err = f.WriteString(id)
			err = errors.Join(err, f.Sync(), f.Close())
		}
		if err == nil {
			err = replaceFile(tmp, path)
		}
		if err != nil {
			return "", errors.Join(err, keyring.Delete(keyService, id))
		}
		// Once published, never discard the key on a directory sync error.
		if err = syncDirectory(dir); err != nil {
			return "", err
		}
		return key, nil
	}
	if err != nil {
		return "", fmt.Errorf("读取数据库密钥标识失败: %w", err)
	}
	key, err := keyring.Get(keyService, string(ref))
	if err != nil {
		return "", fmt.Errorf("无法从系统凭据存储读取数据库密钥: %w", err)
	}
	decoded, err := hex.DecodeString(key)
	if err != nil || len(decoded) != 32 {
		return "", errors.New("数据库密钥格式无效")
	}
	return key, nil
}

func (s *Store) SetEncrypted(ctx context.Context, enabled bool) (result error) {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if s.Encrypted() == enabled {
		return nil
	}
	// Hold admission across the shared -> exclusive -> shared transitions.
	admission := flock.New(filepath.Join(s.dir, ".open.lock"))
	if err := admission.Lock(); err != nil {
		return err
	}
	defer func() { result = errors.Join(result, admission.Unlock()) }()
	if err := removeConversionTemps(s.dir); err != nil {
		return err
	}
	if err := s.access.Unlock(); err != nil {
		return err
	}
	defer func() { result = errors.Join(result, s.access.RLock()) }()
	exclusive, err := s.access.TryLock()
	if err != nil {
		return err
	}
	if !exclusive {
		return errors.New("其他进程正在访问这个历史库，请在它退出后重试")
	}
	defer func() { result = errors.Join(result, s.access.Unlock()) }()
	key := ""
	if enabled {
		key, err = s.loadKey(s.dir, true)
		if err != nil {
			return err
		}
	}
	err = s.convert(ctx, key)
	// Always reset the source/target connection mode, including after a canceled
	// conversion. The caller's expired context must not prevent recovery.
	recovery, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return errors.Join(err, s.restoreWAL(recovery), removeConversionTemps(s.dir))
}

func (s *Store) restoreWAL(ctx context.Context) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "PRAGMA locking_mode=NORMAL"); err != nil {
		return err
	}
	var mode string
	if err = conn.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return fmt.Errorf("恢复数据库 WAL 模式失败 (%s)", mode)
	}
	// NORMAL takes effect after the next access to the database.
	var schema int
	return conn.QueryRowContext(ctx, "PRAGMA schema_version").Scan(&schema)
}

func (s *Store) convert(ctx context.Context, key string) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	s.connector.mu.Lock()
	defer s.connector.mu.Unlock()
	// Moving out of WAL checkpoints committed pages and detects another SQLite
	// client (including earlier Clipory releases unaware of the profile lock).
	var mode string
	if err = conn.QueryRowContext(ctx, "PRAGMA journal_mode=DELETE").Scan(&mode); err != nil {
		return err
	}
	if mode != "delete" {
		return errors.New("历史库正忙，暂时无法转换")
	}
	// Earlier app versions and generic SQLite tools do not know .profile.lock.
	// Retain SQLite's exclusive lock until the verified replacement is ready.
	if err = conn.QueryRowContext(ctx, "PRAGMA locking_mode=EXCLUSIVE").Scan(&mode); err != nil {
		return err
	}
	if mode != "exclusive" {
		return errors.New("无法独占历史库")
	}
	if _, err = conn.ExecContext(ctx, "BEGIN EXCLUSIVE"); err != nil {
		return err
	}
	if _, err = conn.ExecContext(ctx, "COMMIT"); err != nil {
		_, rollbackErr := conn.ExecContext(context.Background(), "ROLLBACK")
		return errors.Join(err, rollbackErr)
	}
	path := filepath.Join(s.dir, conversionFile)
	tmp, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if _, err = conn.ExecContext(ctx, "VACUUM INTO ?", databaseURI(path, key)); err != nil {
		return err
	}
	check, err := sqlite.Open(databaseURI(path, key), fts5.Register)
	if err != nil {
		return err
	}
	var integrity string
	err = check.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity)
	err = errors.Join(err, check.Close())
	if err != nil {
		return err
	}
	if integrity != "ok" {
		return errors.New("数据库完整性校验未通过")
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err = errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	discard := func() error {
		err := conn.Raw(func(any) error { return driver.ErrBadConn })
		if errors.Is(err, driver.ErrBadConn) {
			return nil
		}
		return err
	}
	// Windows refuses replacement while SQLite has an open non-delete-sharing
	// handle. MoveFileEx in turn refuses replacement if a legacy writer opens.
	if runtime.GOOS == "windows" {
		if err = discard(); err != nil {
			return err
		}
	}
	if err = replaceFile(path, s.connector.path); err != nil {
		return err
	}
	s.connector.key = key
	if runtime.GOOS != "windows" {
		err = discard()
	}
	return errors.Join(err, syncDirectory(s.dir))
}
