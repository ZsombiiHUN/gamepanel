package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

type Server struct {
	UUID        string            `json:"uuid"`
	Name        string            `json:"name"`
	OwnerID     int64             `json:"owner_id"`
	NodeID      int64             `json:"node_id"`
	EggID       int64             `json:"egg_id"`
	Port        int               `json:"port"`
	Env         map[string]string `json:"env"`
	Description string            `json:"description"`
	// Image and Startup override the egg's; "" means use the egg's.
	Image   string `json:"image"`
	Startup string `json:"startup"`
	// CrashRestart: the node restarts the server when it crashes.
	CrashRestart bool `json:"crash_restart"`
	// ExternalID is a shop's own id for the server (an order number), unique.
	ExternalID string `json:"external_id"`
	// Suspended: stopped, and only admins can use it, until unsuspended.
	Suspended bool `json:"suspended"`
	// InstallStatus is installing, installed or failed, from what the node
	// last reported.
	InstallStatus string `json:"install_status" enum:"installing,installed,failed"`
	Limits
}

// Install statuses (servers.install_status).
const (
	InstallInstalling = "installing"
	InstallInstalled  = "installed"
	InstallFailed     = "failed"
)

// ErrExternalIDTaken means another server or account already has that external id.
var ErrExternalIDTaken = userErr("that external_id is already used")

// nullable stores "" as NULL, so unique indexes ignore unset ids.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

const srvCols = `uuid,name,owner_id,node_id,egg_id,memory_mb,cpu_pct,port,env,swap_mb,cpuset,pids_limit,io_weight,disk_mb,backup_limit,image,startup,port_limit,database_limit,description,bandwidth_mbit,crash_restart,external_id,suspended,install_status`

func scanServer(sc rowScanner) (Server, error) {
	var v Server
	var env string
	var ext sql.NullString
	if err := sc.Scan(&v.UUID, &v.Name, &v.OwnerID, &v.NodeID, &v.EggID, &v.MemoryMB, &v.CPUPct, &v.Port, &env, &v.SwapMB, &v.CPUSet, &v.PidsLimit, &v.IOWeight, &v.DiskMB, &v.BackupLimit, &v.Image, &v.Startup, &v.PortLimit, &v.DatabaseLimit, &v.Description, &v.BandwidthMbit, &v.CrashRestart, &ext, &v.Suspended, &v.InstallStatus); err != nil {
		return v, nf(err)
	}
	v.ExternalID = ext.String
	if err := json.Unmarshal([]byte(env), &v.Env); err != nil {
		return v, fmt.Errorf("server %s env: %w", v.UUID, err)
	}
	if v.Env == nil {
		v.Env = map[string]string{}
	}
	return v, nil
}

func (s *Store) GetServer(ctx context.Context, uuid string) (Server, error) {
	return scanServer(s.RO.QueryRowContext(ctx, `SELECT `+srvCols+` FROM servers WHERE uuid=?`, uuid))
}

// ListServers returns every server for admins, otherwise the user's own and shared ones.
func (s *Store) ListServers(ctx context.Context, u User) ([]Server, error) {
	q, args := `SELECT `+srvCols+` FROM servers ORDER BY name`, []any{}
	if !u.IsAdmin {
		q, args = `SELECT `+srvCols+` FROM servers WHERE owner_id=? OR uuid IN (SELECT server_uuid FROM server_users WHERE user_id=?) ORDER BY name`, []any{u.ID, u.ID}
	}
	return queryAll(ctx, s.RO, scanServer, q, args...)
}

// CreateServer allocates the first free port in the node's range.
func (s *Store) CreateServer(ctx context.Context, v Server) (Server, error) {
	if err := v.Normalize(); err != nil {
		return v, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return v, err
	}
	defer tx.Rollback()
	if err := checkCapacity(ctx, tx, v.NodeID, "", v.Limits); err != nil {
		return v, err
	}
	port, err := pickPort(ctx, tx, v.NodeID, v.Port)
	if err != nil {
		return v, err
	}
	v.Port = port
	v.CrashRestart = true // on for every new server; owners can turn it off
	v.InstallStatus = InstallInstalling
	if v.Env == nil {
		v.Env = map[string]string{}
	}
	env, err := json.Marshal(v.Env)
	if err != nil {
		return Server{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO servers(`+srvCols+`,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		v.UUID, v.Name, v.OwnerID, v.NodeID, v.EggID, v.MemoryMB, v.CPUPct, v.Port, string(env),
		v.SwapMB, v.CPUSet, v.PidsLimit, v.IOWeight, v.DiskMB, v.BackupLimit, v.Image, v.Startup, v.PortLimit, v.DatabaseLimit, v.Description, v.BandwidthMbit, v.CrashRestart,
		nullable(v.ExternalID), v.Suspended, v.InstallStatus, now()); err != nil {
		if strings.Contains(err.Error(), "servers.external_id") {
			return v, ErrExternalIDTaken
		}
		return v, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO server_ports(node_id,port,server_uuid,created_at) VALUES(?,?,?,?)`, v.NodeID, v.Port, v.UUID, now()); err != nil {
		return v, err
	}
	return v, tx.Commit()
}

func (s *Store) DeleteServer(ctx context.Context, uuid string) error {
	_, err := s.exec(ctx, `DELETE FROM servers WHERE uuid=?`, uuid)
	return err
}

func (s *Store) ServersOnNode(ctx context.Context, nodeID int64) ([]Server, error) {
	return queryAll(ctx, s.RO, scanServer, `SELECT `+srvCols+` FROM servers WHERE node_id=?`, nodeID)
}

// ServerByPrefix finds the server on a node whose uuid starts with prefix
// (the 8 hex characters used in SFTP usernames). Ambiguous prefixes fail.
func (s *Store) ServerByPrefix(ctx context.Context, nodeID int64, prefix string) (Server, error) {
	for _, c := range prefix {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return Server{}, ErrNotFound
		}
	}
	found, err := queryAll(ctx, s.RO, scanServer, `SELECT `+srvCols+` FROM servers WHERE node_id=? AND uuid LIKE ? LIMIT 2`, nodeID, prefix+"%")
	if err != nil {
		return Server{}, err
	}
	if len(found) != 1 {
		return Server{}, ErrNotFound
	}
	return found[0], nil
}

// Labels returns egg and node names by id, so server lists can show them
// without loading install scripts or tokens.
func (s *Store) Labels(ctx context.Context) (eggs, nodes map[int64]string, err error) {
	eggs, nodes = map[int64]string{}, map[int64]string{}
	for table, dst := range map[string]map[int64]string{"eggs": eggs, "nodes": nodes} {
		type label struct {
			id   int64
			name string
		}
		labels, qerr := queryAll(ctx, s.RO, func(sc rowScanner) (label, error) {
			var l label
			err := sc.Scan(&l.id, &l.name)
			return l, err
		}, `SELECT id,name FROM `+table) // table comes from the fixed map above
		if qerr != nil {
			return nil, nil, qerr
		}
		for _, l := range labels {
			dst[l.id] = l.name
		}
	}
	return eggs, nodes, nil
}

// RenameServer changes a server's name and description.
func (s *Store) RenameServer(ctx context.Context, uuid, name, description string) error {
	res, err := s.exec(ctx, `UPDATE servers SET name=?, description=? WHERE uuid=?`, name, description, uuid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetOwner hands a server to another account. If that account was a
// subuser, its subuser entry goes: an owner holds every permission.
func (s *Store) SetOwner(ctx context.Context, uuid, email string) (User, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	var u User
	if err := tx.QueryRowContext(ctx, `SELECT id,email,is_admin FROM users WHERE email=?`, strings.ToLower(strings.TrimSpace(email))).Scan(&u.ID, &u.Email, &u.IsAdmin); err != nil {
		return u, userErr("no account with that email")
	}
	res, err := tx.ExecContext(ctx, `UPDATE servers SET owner_id=? WHERE uuid=?`, u.ID, uuid)
	if err != nil {
		return u, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return u, ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM server_users WHERE server_uuid=? AND user_id=?`, uuid, u.ID); err != nil {
		return u, err
	}
	return u, tx.Commit()
}

// ForceDeleteServer removes a server whose node is offline and queues its
// container and files for removal when the node next connects.
func (s *Store) ForceDeleteServer(ctx context.Context, v Server) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO node_cleanup(node_id,server_uuid,created_at) VALUES(?,?,?)`, v.NodeID, v.UUID, now()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM servers WHERE uuid=?`, v.UUID); err != nil {
		return err
	}
	return tx.Commit()
}
