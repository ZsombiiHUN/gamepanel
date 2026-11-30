// Package eggs holds the game templates that ship with the panel, so
// first-run setup can install them without a download.
package eggs

import (
	"embed"
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:embed minecraft/*.json
var files embed.FS

// Bundled is one template that ships with the panel.
type Bundled struct {
	ID   string // "minecraft/paper"
	Game string // "minecraft"
	Raw  []byte // the PTDL JSON
}

// List returns the bundled templates, sorted by ID.
func List() ([]Bundled, error) {
	var out []Bundled
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".json" {
			return err
		}
		raw, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		out = append(out, Bundled{ID: strings.TrimSuffix(p, ".json"), Game: path.Dir(p), Raw: raw})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, err
}
