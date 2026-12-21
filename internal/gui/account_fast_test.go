package gui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"

	"strings"
	"testing"

	"github.com/yetone/magpie/internal/agentenv"
	"github.com/yetone/magpie/internal/settings"
)

func TestAccountFastSettings(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(h, "AppData", "Local"))
	for _, v := range agentenv.Vars {
		t.Setenv(v, "")
	}
	handler := Handler(nil, nil)
	post := func(path, body string) {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", path, body, rec.Code, rec.Body)
		}
	}

	post("/api/settings/codex-fast", `{"user":"A","mode":"on"}`)
	post("/api/settings/codex-fast", `{"user":"b","mode":"off"}`)
	modes := settings.Load().CodexFastModes
	if modes["a"] != "on" || modes["b"] != "off" {
		t.Fatal(modes)
	}
	post("/api/settings/codex-fast", `{"user":"a","mode":"follow"}`)
	modes = settings.Load().CodexFastModes
	if len(modes) != 1 || modes["b"] != "off" {
		t.Fatal(modes)
	}
}
