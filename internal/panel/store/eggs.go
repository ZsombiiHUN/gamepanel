package store

import (
	"context"
	"encoding/json"
	"fmt"
)

type EggVar struct {
	Env         string `json:"env"`
	Name        string `json:"name"`
	Default     string `json:"default"`
	Description string `json:"description"`
	// UserViewable and UserEditable decide whether server owners and
	// subusers see and change the value; admins always do both.
	UserViewable bool `json:"user_viewable"`
	UserEditable bool `json:"user_editable"`
	// Rules are Pterodactyl's validation rules, e.g. "required|string|max:20"
	// (see ValidateVar for the supported set).
	Rules string `json:"rules"`
}

// EggImage is one Docker image an egg offers, such as "Java 21".
type EggImage struct {
	Label string `json:"label"`
	Image string `json:"image"`
}

type Egg struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	DockerImage string `json:"docker_image" doc:"the default image (the first of docker_images)"`
	// DockerImages lists every image the egg offers, default first.
	DockerImages []EggImage `json:"docker_images" nullable:"false"`
	Startup      string     `json:"startup"`
	Stop         string     `json:"stop"`
	Variables    []EggVar   `json:"variables"`
	// Optional install step: Script runs once in a throwaway InstallImage
	// container with the server's data dir mounted at /mnt/server.
	InstallImage      string `json:"install_image"`
	InstallEntrypoint string `json:"install_entrypoint"`
	InstallScript     string `json:"install_script"`
	// Features is the egg's Pterodactyl "features" list ("eula",
	// "java_version", ...); the UI offers game-specific help from it.
	Features []string `json:"features" nullable:"false"`
	// Done lists console text that means the server has started; while it
	// is set, the server reports "starting" until one is printed.
	Done []string `json:"done" nullable:"false"`
	// ConfigFiles are the egg's config.files: config files the node edits
	// before each start, such as the port in server.properties.
	ConfigFiles []EggConfigFile `json:"config_files" nullable:"false"`
}

// EggConfigFile is one file of an egg's config.files.
type EggConfigFile struct {
	File   string `json:"file"`
	Parser string `json:"parser" enum:"properties,ini,yaml,yml,json,file,xml"`
	// Find lists the keys to set, in the egg's order. Values may hold
	// Pterodactyl placeholders such as {{server.build.default.port}}.
	Find []EggFind `json:"find" nullable:"false"`
}

// EggFind sets one key of a config file.
type EggFind struct {
	Key string `json:"key"`
	// IfValue: only change the key while its value is this ("regex:" for a
	// pattern, whose match is replaced).
	IfValue *string `json:"if_value,omitempty" doc:"absent: always set the key; \"\": only while its value is empty"`
	Value   string  `json:"value"`
}

func (s *Store) CreateEgg(ctx context.Context, e Egg) (Egg, error) {
	e = eggDefaults(e)
	cols, err := eggRow(e)
	if err != nil {
		return Egg{}, err
	}
	res, err := s.exec(ctx, `INSERT INTO eggs(`+eggInsertCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, append(cols, now())...)
	if err != nil {
		return Egg{}, err
	}
	e.ID, _ = res.LastInsertId()
	return e, nil
}

const eggInsertCols = `name,description,docker_image,docker_images,startup,stop,variables,install_image,install_entrypoint,install_script,features,done,config_files,created_at`

// eggDefaults fills what an egg may leave out.
func eggDefaults(e Egg) Egg {
	if len(e.DockerImages) == 0 && e.DockerImage != "" {
		e.DockerImages = []EggImage{{Label: e.DockerImage, Image: e.DockerImage}}
	}
	if e.DockerImage == "" && len(e.DockerImages) > 0 {
		e.DockerImage = e.DockerImages[0].Image
	}
	if e.Variables == nil {
		e.Variables = []EggVar{}
	}
	if e.Features == nil {
		e.Features = []string{}
	}
	if e.Done == nil {
		e.Done = []string{}
	}
	if e.ConfigFiles == nil {
		e.ConfigFiles = []EggConfigFile{}
	}
	return e
}

// eggRow is an egg's values for eggInsertCols, without created_at.
func eggRow(e Egg) ([]any, error) {
	e = eggDefaults(e)
	var enc [5]string
	for i, v := range []any{e.DockerImages, e.Variables, e.Features, e.Done, e.ConfigFiles} {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		enc[i] = string(b)
	}
	return []any{e.Name, e.Description, e.DockerImage, enc[0], e.Startup, e.Stop, enc[1], e.InstallImage, e.InstallEntrypoint, e.InstallScript, enc[2], enc[3], enc[4]}, nil
}

func scanEgg(sc rowScanner) (Egg, error) {
	var e Egg
	var vars, imgs, feats, done, files string
	if err := sc.Scan(&e.ID, &e.Name, &e.Description, &e.DockerImage, &imgs, &e.Startup, &e.Stop, &vars, &e.InstallImage, &e.InstallEntrypoint, &e.InstallScript, &feats, &done, &files); err != nil {
		return e, nf(err)
	}
	if err := json.Unmarshal([]byte(files), &e.ConfigFiles); err != nil {
		return e, fmt.Errorf("egg %d config files: %w", e.ID, err)
	}
	if e.ConfigFiles == nil {
		e.ConfigFiles = []EggConfigFile{}
	}
	if err := json.Unmarshal([]byte(feats), &e.Features); err != nil {
		return e, fmt.Errorf("egg %d features: %w", e.ID, err)
	}
	if err := json.Unmarshal([]byte(done), &e.Done); err != nil {
		return e, fmt.Errorf("egg %d done: %w", e.ID, err)
	}
	if e.Features == nil {
		e.Features = []string{}
	}
	if e.Done == nil {
		e.Done = []string{}
	}
	if err := json.Unmarshal([]byte(vars), &e.Variables); err != nil {
		return e, fmt.Errorf("egg %d variables: %w", e.ID, err)
	}
	if e.Variables == nil {
		e.Variables = []EggVar{}
	}
	if err := json.Unmarshal([]byte(imgs), &e.DockerImages); err != nil {
		return e, fmt.Errorf("egg %d docker images: %w", e.ID, err)
	}
	if len(e.DockerImages) == 0 {
		e.DockerImages = []EggImage{{Label: e.DockerImage, Image: e.DockerImage}}
	}
	return e, nil
}

const eggCols = `id,name,description,docker_image,docker_images,startup,stop,variables,install_image,install_entrypoint,install_script,features,done,config_files`

func (s *Store) GetEgg(ctx context.Context, id int64) (Egg, error) {
	return scanEgg(s.RO.QueryRowContext(ctx, `SELECT `+eggCols+` FROM eggs WHERE id=?`, id))
}

func (s *Store) ListEggs(ctx context.Context) ([]Egg, error) {
	return queryAll(ctx, s.RO, scanEgg, `SELECT `+eggCols+` FROM eggs ORDER BY name`)
}

// EggFeatures maps every egg to its feature list.
func (s *Store) EggFeatures(ctx context.Context) (map[int64][]string, error) {
	type row struct {
		id    int64
		feats []string
	}
	rows, err := queryAll(ctx, s.RO, func(sc rowScanner) (row, error) {
		var r row
		var raw string
		if err := sc.Scan(&r.id, &raw); err != nil {
			return r, err
		}
		// The column is written by GamePanel; a value that does not parse
		// means "no features" rather than failing every server listing.
		_ = json.Unmarshal([]byte(raw), &r.feats)
		if r.feats == nil {
			r.feats = []string{}
		}
		return r, nil
	}, `SELECT id,features FROM eggs`)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]string, len(rows))
	for _, r := range rows {
		out[r.id] = r.feats
	}
	return out, nil
}
