package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Router struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	URL          string    `json:"url"`
	Username     string    `json:"username"`
	PasswordEnc  string    `json:"-"`
	WANIP        string    `json:"wanIp"`
	LANIP        string    `json:"lanIp"`
	WANInterface string    `json:"wanInterface"`
	LANInterface string    `json:"lanInterface"`
	MgmtCIDR     string    `json:"mgmtCidr"`
	InsecureTLS  bool      `json:"insecureTls"`
	SortOrder    int       `json:"sortOrder"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Store struct {
	db *sql.DB
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "panel.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS routers (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  url TEXT NOT NULL,
  username TEXT NOT NULL,
  password_enc TEXT NOT NULL,
  wan_ip TEXT NOT NULL,
  lan_ip TEXT NOT NULL DEFAULT '',
  wan_interface TEXT NOT NULL DEFAULT 'ether1',
  lan_interface TEXT NOT NULL DEFAULT 'ether2',
  mgmt_cidr TEXT NOT NULL DEFAULT '',
  insecure_tls INTEGER NOT NULL DEFAULT 1,
  sort_order INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);`)
	if err != nil {
		return err
	}
	// Older DBs may miss sort_order
	_, _ = s.db.Exec(`ALTER TABLE routers ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0`)
	_, _ = s.db.Exec(`ALTER TABLE routers ADD COLUMN lan_ip TEXT NOT NULL DEFAULT ''`)
	_, err = s.db.Exec(`
CREATE TABLE IF NOT EXISTS pending_hosts (
  router_id TEXT NOT NULL,
  name TEXT NOT NULL,
  private_ip TEXT NOT NULL,
  created_at TEXT NOT NULL,
  PRIMARY KEY (router_id, name)
);`)
	return err
}

func (s *Store) ListRouters() ([]Router, error) {
	rows, err := s.db.Query(`
SELECT id, name, url, username, password_enc, wan_ip, lan_ip, wan_interface, lan_interface, mgmt_cidr, insecure_tls, sort_order, created_at, updated_at
FROM routers ORDER BY sort_order ASC, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Router
	for rows.Next() {
		r, err := scanRouter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetRouter(id string) (Router, error) {
	row := s.db.QueryRow(`
SELECT id, name, url, username, password_enc, wan_ip, lan_ip, wan_interface, lan_interface, mgmt_cidr, insecure_tls, sort_order, created_at, updated_at
FROM routers WHERE id = ?`, id)
	return scanRouter(row)
}

func (s *Store) nextSortOrder() (int, error) {
	var max sql.NullInt64
	err := s.db.QueryRow(`SELECT MAX(sort_order) FROM routers`).Scan(&max)
	if err != nil {
		return 0, err
	}
	if !max.Valid {
		return 0, nil
	}
	return int(max.Int64) + 1, nil
}

func (s *Store) CreateRouter(r Router) error {
	if r.SortOrder == 0 {
		n, err := s.nextSortOrder()
		if err != nil {
			return err
		}
		r.SortOrder = n
	}
	_, err := s.db.Exec(`
INSERT INTO routers (id, name, url, username, password_enc, wan_ip, lan_ip, wan_interface, lan_interface, mgmt_cidr, insecure_tls, sort_order, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.Name, r.URL, r.Username, r.PasswordEnc, r.WANIP, r.LANIP, r.WANInterface, r.LANInterface, r.MgmtCIDR, boolToInt(r.InsecureTLS), r.SortOrder,
		r.CreatedAt.UTC().Format(time.RFC3339), r.UpdatedAt.UTC().Format(time.RFC3339))
	return err
}

func (s *Store) UpdateRouter(r Router) error {
	res, err := s.db.Exec(`
UPDATE routers SET name=?, url=?, username=?, password_enc=?, wan_ip=?, lan_ip=?, wan_interface=?, lan_interface=?, mgmt_cidr=?, insecure_tls=?, sort_order=?, updated_at=?
WHERE id=?`,
		r.Name, r.URL, r.Username, r.PasswordEnc, r.WANIP, r.LANIP, r.WANInterface, r.LANInterface, r.MgmtCIDR, boolToInt(r.InsecureTLS), r.SortOrder,
		r.UpdatedAt.UTC().Format(time.RFC3339), r.ID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("router not found")
	}
	return nil
}

func (s *Store) DeleteRouter(id string) error {
	res, err := s.db.Exec(`DELETE FROM routers WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("router not found")
	}
	return nil
}

func (s *Store) MoveRouter(id string, toIndex int) error {
	list, err := s.ListRouters()
	if err != nil {
		return err
	}
	from := -1
	for i, r := range list {
		if r.ID == id {
			from = i
			break
		}
	}
	if from < 0 {
		return fmt.Errorf("router not found")
	}
	if toIndex < 0 {
		toIndex = 0
	}
	if toIndex >= len(list) {
		toIndex = len(list) - 1
	}
	if from == toIndex {
		return nil
	}
	item := list[from]
	list = append(list[:from], list[from+1:]...)
	list = append(list[:toIndex], append([]Router{item}, list[toIndex:]...)...)

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339)
	for i, r := range list {
		if _, err := tx.Exec(`UPDATE routers SET sort_order=?, updated_at=? WHERE id=?`, i, now, r.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRouter(row rowScanner) (Router, error) {
	var r Router
	var insecure int
	var created, updated string
	err := row.Scan(&r.ID, &r.Name, &r.URL, &r.Username, &r.PasswordEnc, &r.WANIP, &r.LANIP, &r.WANInterface, &r.LANInterface, &r.MgmtCIDR, &insecure, &r.SortOrder, &created, &updated)
	if err != nil {
		return r, err
	}
	r.InsecureTLS = insecure != 0
	r.CreatedAt, _ = time.Parse(time.RFC3339, created)
	r.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return r, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
