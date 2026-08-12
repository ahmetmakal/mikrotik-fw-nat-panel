package store

import (
	"database/sql"
	"fmt"
	"time"
)

type PendingHost struct {
	RouterID  string    `json:"routerId"`
	Name      string    `json:"name"`
	PrivateIP string    `json:"privateIp"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Store) ListPendingHosts(routerID string) ([]PendingHost, error) {
	rows, err := s.db.Query(`
SELECT router_id, name, private_ip, created_at
FROM pending_hosts WHERE router_id = ? ORDER BY created_at ASC, name COLLATE NOCASE`, routerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PendingHost
	for rows.Next() {
		var p PendingHost
		var created string
		if err := rows.Scan(&p.RouterID, &p.Name, &p.PrivateIP, &created); err != nil {
			return nil, err
		}
		p.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, p)
	}
	if out == nil {
		out = []PendingHost{}
	}
	return out, rows.Err()
}

func (s *Store) GetPendingHost(routerID, name string) (PendingHost, error) {
	var p PendingHost
	var created string
	err := s.db.QueryRow(`
SELECT router_id, name, private_ip, created_at
FROM pending_hosts WHERE router_id = ? AND name = ?`, routerID, name).
		Scan(&p.RouterID, &p.Name, &p.PrivateIP, &created)
	if err == sql.ErrNoRows {
		return p, fmt.Errorf("pending host not found")
	}
	if err != nil {
		return p, err
	}
	p.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return p, nil
}

func (s *Store) CreatePendingHost(p PendingHost) error {
	_, err := s.db.Exec(`
INSERT INTO pending_hosts (router_id, name, private_ip, created_at)
VALUES (?, ?, ?, ?)`, p.RouterID, p.Name, p.PrivateIP, p.CreatedAt.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("create pending host: %w", err)
	}
	return nil
}

func (s *Store) UpdatePendingHost(routerID, name, newName, privateIP string) error {
	res, err := s.db.Exec(`
UPDATE pending_hosts SET name = ?, private_ip = ?
WHERE router_id = ? AND name = ?`, newName, privateIP, routerID, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("pending host not found")
	}
	return nil
}

func (s *Store) DeletePendingHost(routerID, name string) error {
	_, err := s.db.Exec(`DELETE FROM pending_hosts WHERE router_id = ? AND name = ?`, routerID, name)
	return err
}
