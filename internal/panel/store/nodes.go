package store

import "context"

type Node struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	PortStart int    `json:"port_start"`
	PortEnd   int    `json:"port_end"`
	// Capacity (0 = not tracked) and what servers have been allocated so far.
	MemoryMB        int64 `json:"memory_mb"`
	DiskMB          int64 `json:"disk_mb"`
	OverallocatePct int64 `json:"overallocate_pct"`
	AllocatedMemory int64 `json:"allocated_memory_mb"`
	AllocatedDisk   int64 `json:"allocated_disk_mb"`
	// Where SFTP clients reach this node. An empty host means the panel's own
	// host name; port 0 means the port the daemon reports.
	SFTPHost string `json:"sftp_host"`
	SFTPPort int    `json:"sftp_port"`
	// LocationID is the location the node is in, 0 = none.
	LocationID int64 `json:"location_id"`
}

const nodeCols = `id,name,port_start,port_end,memory_mb,disk_mb,overallocate_pct,sftp_host,sftp_port,COALESCE(location_id,0),
	(SELECT COALESCE(SUM(memory_mb),0) FROM servers WHERE node_id=nodes.id),
	(SELECT COALESCE(SUM(disk_mb),0) FROM servers WHERE node_id=nodes.id)`

func scanNode(sc rowScanner) (Node, error) {
	var n Node
	err := sc.Scan(&n.ID, &n.Name, &n.PortStart, &n.PortEnd, &n.MemoryMB, &n.DiskMB, &n.OverallocatePct, &n.SFTPHost, &n.SFTPPort, &n.LocationID, &n.AllocatedMemory, &n.AllocatedDisk)
	return n, err
}

// CreateNode returns the node and its one-time enrollment token.
func (s *Store) CreateNode(ctx context.Context, name string, ps, pe int) (Node, string, error) {
	tok, h := NewToken()
	res, err := s.exec(ctx, `INSERT INTO nodes(name,token_hash,port_start,port_end,created_at) VALUES(?,?,?,?,?)`, name, h, ps, pe, now())
	if err != nil {
		return Node{}, "", err
	}
	id, _ := res.LastInsertId()
	return Node{ID: id, Name: name, PortStart: ps, PortEnd: pe}, tok, nil
}

func (s *Store) NodeByToken(ctx context.Context, token string) (Node, error) {
	n, err := scanNode(s.RO.QueryRowContext(ctx, `SELECT `+nodeCols+` FROM nodes WHERE token_hash=?`, HashToken(token)))
	return n, nf(err)
}

func (s *Store) GetNode(ctx context.Context, id int64) (Node, error) {
	n, err := scanNode(s.RO.QueryRowContext(ctx, `SELECT `+nodeCols+` FROM nodes WHERE id=?`, id))
	return n, nf(err)
}

func (s *Store) ListNodes(ctx context.Context) ([]Node, error) {
	return queryAll(ctx, s.RO, scanNode, `SELECT `+nodeCols+` FROM nodes ORDER BY id`)
}

// DeleteNode removes a node that hosts no servers (ErrNodeInUse otherwise).
func (s *Store) DeleteNode(ctx context.Context, id int64) error {
	var n int
	if err := s.RO.QueryRowContext(ctx, `SELECT COUNT(*) FROM servers WHERE node_id=?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrNodeInUse
	}
	res, err := s.exec(ctx, `DELETE FROM nodes WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// NodeCleanup lists the servers a node still has to remove.
func (s *Store) NodeCleanup(ctx context.Context, nodeID int64) ([]string, error) {
	return queryAll(ctx, s.RO, func(sc rowScanner) (string, error) {
		var id string
		err := sc.Scan(&id)
		return id, err
	}, `SELECT server_uuid FROM node_cleanup WHERE node_id=? ORDER BY created_at`, nodeID)
}

// NodeCleanupDone drops a finished removal.
func (s *Store) NodeCleanupDone(ctx context.Context, nodeID int64, uuid string) error {
	_, err := s.exec(ctx, `DELETE FROM node_cleanup WHERE node_id=? AND server_uuid=?`, nodeID, uuid)
	return err
}
