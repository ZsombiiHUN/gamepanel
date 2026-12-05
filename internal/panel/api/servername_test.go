package api

import "testing"

func TestServerName(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"  Survival  ":           "Survival",
		"Mátyás szervere":        "Mátyás szervere",
		"日本のサーバー":                "日本のサーバー",
		"🎮":                      "🎮",
		"👨\u200d👩\u200d👧 family": "👨\u200d👩\u200d👧 family", // emoji joined with zero-width joiners
		"#1":                     "#1",
		"a\u200bb":               "a\u200bb", // a zero-width space between visible letters is harmless
	} {
		got, err := serverName(raw)
		if err != nil || got != want {
			t.Errorf("serverName(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for name, raw := range map[string]string{
		"empty":                 "   ",
		"two lines":             "a\nb",
		"control":               "a\x07b",
		"direction override":    "abc\u202edcba",
		"zero-width spaces":     "\u200b\u200b",
		"zero-width joiners":    "\u200d\u200c",
		"word joiner and BOM":   "\u2060\ufeff",
		"Hangul filler":         "\u3164",
		"half-width filler":     "\uffa0\uffa0",
		"blank Braille":         "\u2800",
		"combining marks only":  "\u0301\u0308",
		"ideographic space":     "\u3000",
		"no-break and en space": "\u00a0\u2002",
	} {
		if got, err := serverName(raw); err == nil {
			t.Errorf("%s (%q): accepted as %q", name, raw, got)
		}
	}
}
