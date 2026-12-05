package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/ptero"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

const importUsage = `Usage: panel import-pterodactyl [flags]

Reads a Pterodactyl 1.x panel's database (read-only) and prints what an
import into GamePanel would bring over, change or leave out. Nothing is
written anywhere unless --apply is given.

Where to read from (one of):
  --env FILE       Pterodactyl's .env (e.g. /var/www/pterodactyl/.env): the
                   database login and APP_KEY are read from it
  --dsn DSN        user:password@tcp(host:3306)/panel, or GAMEPANEL_PTERO_DSN

Flags:
  --app-key KEY    Pterodactyl's APP_KEY (base64:...), or GAMEPANEL_PTERO_APP_KEY;
                   needed to keep two-factor and import database hosts
  --unlimited-memory MB
                   memory for servers that had no limit (default 4096)
  --apply          write the import into this panel's database (GAMEPANEL_DB),
                   all at once; the panel must have no nodes, servers, eggs or
                   database hosts yet. Prints each node's new token.

Use a database user that can only read (GRANT SELECT).
`

func importPterodactyl(args []string) error {
	fs := flag.NewFlagSet("import-pterodactyl", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, importUsage) }
	envFile := fs.String("env", "", "")
	dsn := fs.String("dsn", os.Getenv("GAMEPANEL_PTERO_DSN"), "")
	appKey := fs.String("app-key", os.Getenv("GAMEPANEL_PTERO_APP_KEY"), "")
	unlimited := fs.Int64("unlimited-memory", ptero.DefaultUnlimitedMemoryMB, "")
	apply := fs.Bool("apply", false, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *unlimited < 64 || *unlimited > 1<<20 {
		return errors.New("--unlimited-memory must be 64 to 1048576 MB")
	}
	cfg, key, err := importSource(*envFile, *dsn, *appKey)
	if err != nil {
		return err
	}
	var k ptero.AppKey
	if key != "" {
		if k, err = ptero.ParseAppKey(key); err != nil {
			return err
		}
	}
	conn, err := mysql.NewConnector(cfg)
	if err != nil {
		return err
	}
	db := sql.OpenDB(conn)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	src, err := ptero.Read(ctx, db)
	if err != nil {
		return fmt.Errorf("read Pterodactyl's database: %w", err)
	}
	plan := ptero.Build(src, ptero.Options{AppKey: k, UnlimitedMemoryMB: *unlimited})
	if err := ptero.WriteReport(os.Stdout, src, plan, *apply); err != nil || !*apply {
		return err
	}
	if plan.Blocked() {
		return errors.New("nothing was imported: fix the items under \"Must be fixed before --apply\" first")
	}
	return applyImport(ctx, plan)
}

// panelEnvFile is where the installer keeps the panel's settings; tests
// point it elsewhere.
var panelEnvFile = "/etc/gamepanel/panel.env"

// existingPanelDB finds the database of the panel that runs here, for a
// command that works on it: GAMEPANEL_DB, else the installer's panel.env (so
// a plain `sudo panel reset-2fa ...` finds it, with the panel's other
// settings). It never creates one: a command against a new, empty database would
// only report "no such user", and leave a stray panel.db behind.
func existingPanelDB() (string, os.FileInfo, error) {
	return panelDB(false)
}

// panelDB is existingPanelDB; with create, a database that does not exist yet
// is fine (fi is nil) and is made by the command: create-admin before the
// panel's first start, as install.sh --email does. Not by root in a folder
// the panel's user owns, though: the panel could not open a root-owned file.
func panelDB(create bool) (string, os.FileInfo, error) {
	dbPath := os.Getenv("GAMEPANEL_DB")
	if dbPath == "" {
		if env, err := readDotEnv(panelEnvFile); err == nil && env["GAMEPANEL_DB"] != "" {
			dbPath = env["GAMEPANEL_DB"]
			// The panel's other settings too (GAMEPANEL_SECRET_KEY, the public
			// address for reset links); ones set in the environment win.
			for k, v := range env {
				if strings.HasPrefix(k, "GAMEPANEL_") && os.Getenv(k) == "" {
					_ = os.Setenv(k, v)
				}
			}
		} else {
			dbPath = "./panel.db"
		}
	}
	fi, err := os.Stat(dbPath) //nolint:gosec // G703: the admin's own setting, run by the admin
	if create && errors.Is(err, os.ErrNotExist) {
		if dir, derr := os.Stat(filepath.Dir(dbPath)); derr == nil && os.Geteuid() == 0 { //nolint:gosec // G703: as below
			if st, ok := dir.Sys().(*syscall.Stat_t); ok && st.Uid != 0 {
				return "", nil, fmt.Errorf("%s does not exist yet, and the panel could not open it if root made it; run this as the panel's user (runuser -u gamepanel -- panel <command>)", dbPath)
			}
		}
		return dbPath, nil, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w. Set GAMEPANEL_DB to the panel's database (see %s), and start the panel once first", dbPath, err, panelEnvFile)
	}
	if _, err := os.Stat(dbPath + ".key"); err != nil && os.Getenv("GAMEPANEL_SECRET_KEY") == "" { //nolint:gosec // G703: as above
		// loadSecretKey would make a new key the panel then cannot read.
		return "", nil, fmt.Errorf("%s.key: %w. Start the panel once first, or set GAMEPANEL_SECRET_KEY as the panel has it", dbPath, err)
	}
	return dbPath, fi, nil
}

// applyImport writes the plan into this panel's database.
func applyImport(ctx context.Context, plan *ptero.Plan) error {
	dbPath, fi, err := existingPanelDB()
	if err != nil {
		return err
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	if err := loadSecretKey(st, dbPath); err != nil {
		_ = st.Close()
		return err
	}
	res, err := st.ImportPanel(ctx, plan.Import())
	cerr := st.Close()
	giveBack(dbPath, fi)
	if err != nil {
		return fmt.Errorf("nothing was imported: %w", err)
	}
	if cerr != nil {
		return cerr
	}
	abs, _ := filepath.Abs(dbPath)
	return ptero.WriteApplied(os.Stdout, plan, res, abs, os.Getenv("GAMEPANEL_PUBLIC_URL"))
}

// giveBack hands SQLite's side files back to the database's owner: run as
// root, the import may have created them, and the panel (its own user) must
// still open them.
func giveBack(dbPath string, db os.FileInfo) {
	st, ok := db.Sys().(*syscall.Stat_t)
	if !ok || os.Geteuid() != 0 {
		return
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		_ = os.Lchown(dbPath+suffix, int(st.Uid), int(st.Gid)) // absent files are fine
	}
}

// importSource works out the database to read and the APP_KEY, from a
// Pterodactyl .env file or from a DSN. Flags win over the .env file.
func importSource(envFile, dsn, appKey string) (*mysql.Config, string, error) {
	var cfg *mysql.Config
	switch {
	case dsn != "":
		c, err := mysql.ParseDSN(dsn)
		if err != nil {
			return nil, "", fmt.Errorf("--dsn: %w", err)
		}
		cfg = c
	case envFile != "":
		env, err := readDotEnv(envFile)
		if err != nil {
			return nil, "", err
		}
		if env["DB_CONNECTION"] != "" && env["DB_CONNECTION"] != "mysql" && env["DB_CONNECTION"] != "mariadb" {
			return nil, "", fmt.Errorf("%s: DB_CONNECTION is %q; only MySQL/MariaDB is supported", envFile, env["DB_CONNECTION"])
		}
		cfg = mysql.NewConfig()
		cfg.User, cfg.Passwd, cfg.DBName = env["DB_USERNAME"], env["DB_PASSWORD"], env["DB_DATABASE"]
		host, port := env["DB_HOST"], env["DB_PORT"]
		if host == "" {
			host = "127.0.0.1"
		}
		if port == "" {
			port = "3306"
		}
		cfg.Net, cfg.Addr = "tcp", net.JoinHostPort(host, port)
		if appKey == "" {
			appKey = env["APP_KEY"]
		}
	default:
		return nil, "", errors.New("say where Pterodactyl's database is: --env /var/www/pterodactyl/.env or --dsn (see panel import-pterodactyl -h)")
	}
	cfg.ParseTime = false
	cfg.Timeout = 10 * time.Second
	cfg.ReadTimeout = time.Minute
	return cfg, appKey, nil
}

// readDotEnv reads KEY=value lines, as Laravel's .env has them. Quotes around
// a value are removed; ${...} references are not expanded.
func readDotEnv(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		} else if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		out[strings.TrimSpace(k)] = v
	}
	return out, sc.Err()
}
