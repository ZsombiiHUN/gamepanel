-- +goose Up
-- Panel settings chosen in the browser (first-run setup). A GAMEPANEL_*
-- environment variable that is set wins over the row of the same setting.
-- setup_code is the one-time code that unlocks first-run setup; it is
-- removed when the first administrator is made.
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- +goose Down
DROP TABLE settings;
