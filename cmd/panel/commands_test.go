package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Maintenance commands work on the running panel's database: found through
// the installer's panel.env, never created by accident.
func TestCommandsUseThePanelsDatabase(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data", "panel.db")
	if err := os.Mkdir(filepath.Dir(db), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GAMEPANEL_SECRET_KEY", "")
	t.Setenv("GAMEPANEL_PUBLIC_URL", "")
	t.Chdir(t.TempDir()) // where a stray ./panel.db would land
	old := panelEnvFile
	t.Cleanup(func() { panelEnvFile = old })

	// create-admin may make the database: the installer runs it before the
	// panel's first start.
	t.Setenv("GAMEPANEL_DB", db)
	if err := run([]string{"create-admin", "owner@example.com"}); err != nil {
		t.Fatalf("create-admin on a new database: %v", err)
	}

	// Without GAMEPANEL_DB, the installer's panel.env says where it is.
	if err := os.Unsetenv("GAMEPANEL_DB"); err != nil {
		t.Fatal(err)
	}
	panelEnvFile = filepath.Join(dir, "panel.env")
	if err := os.WriteFile(panelEnvFile, []byte("# settings\nGAMEPANEL_DB="+db+"\nGAMEPANEL_PUBLIC_URL=https://panel.example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"reset-2fa", "owner@example.com"}); err != nil {
		t.Fatalf("reset-2fa through panel.env: %v", err)
	}
	if got := os.Getenv("GAMEPANEL_PUBLIC_URL"); got != "https://panel.example.com" {
		t.Errorf("panel.env's other settings not loaded: GAMEPANEL_PUBLIC_URL=%q", got)
	}
	t.Setenv("GAMEPANEL_PUBLIC_URL", "")                // restored after the test
	if err := os.Unsetenv("GAMEPANEL_DB"); err != nil { // a real command is one process; this test is one for all
		t.Fatal(err)
	}

	// With neither, the command explains instead of making an empty
	// database and answering "no such user".
	panelEnvFile = filepath.Join(dir, "missing.env")
	for _, cmd := range [][]string{{"reset-2fa", "owner@example.com"}, {"reset-link", "owner@example.com"}, {"setup-code"}} {
		err := run(cmd)
		if err == nil || !strings.Contains(err.Error(), "GAMEPANEL_DB") {
			t.Errorf("%s without a database: %v", cmd[0], err)
		}
	}
	if _, err := os.Stat("panel.db"); err == nil {
		t.Fatal("a command created ./panel.db")
	}
}
