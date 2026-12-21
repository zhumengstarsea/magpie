package gateway

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

func TestAccountFastWire(t *testing.T) {
	out := false
	tried := tierLogins(t, "team", &out, nil)
	set := func(first, second string) {
		if err := settings.Edit(func(s *settings.Settings) error {
			s.CodexFastModes = map[string]string{"plus@example.com": first, "pro@example.com": second}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	s := New()
	send := func(tier, want string) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", CodexPath+"/responses", strings.NewReader(`{"model":"gpt-6-luna","input":"ping","stream":true,"service_tier":"`+tier+`"}`))
		req.Header.Set("Authorization", "Bearer chatgpt-token")
		req.Header.Set("chatgpt-account-id", "acct-plus")
		req.Header.Set("User-Agent", "codex_cli_rs/0.177.4")
		s.Handler().ServeHTTP(rec, req)
		tries := s.trace.routes[len(s.trace.routes)-1].Tries
		levels := strings.Split(want, ",")
		if len(tries) != len(levels) {
			t.Fatalf("got %d tries, want %d", len(tries), len(levels))
		}
		for i, level := range levels {
			if !tries[i].TierKnown || tries[i].Tier != strings.Split(level, ":")[1] {
				t.Fatalf("try %d sent %q, expected %s", i, tries[i].Tier, level)
			}
		}
		if got := strings.Join(tried(), ","); got != want || rec.Code != 200 {
			t.Fatalf("got %q want %q HTTP %d", got, want, rec.Code)
		}
	}
	set("off", "on")
	send("priority", "acct-plus:")
	set("on", "off")
	send("default", "acct-plus:priority")
	set("", "")
	send("priority", "acct-plus:priority")
	set("off", "on")
	out = true
	send("ultrafast", "acct-pro:ultrafast,acct-plus:")
	b := []byte(`{"model":"gpt-6-luna","service_tier":"priority"}`)
	for _, a := range []*provider.Account{nil, {Agent: "claude", User: "plus@example.com"}, {Agent: "codex", User: "other"}} {
		if got, _ := codexAccountFast(a, b); string(got) != string(b) {
			t.Error("unrelated account changed")
		}
	}
}
func TestAccountFastRelay(t *testing.T) {
	tried := tierLogins(t, "team", nil, nil)
	s := New()
	for _, mode := range []string{"on", "off", "follow"} {
		if err := settings.Edit(func(cfg *settings.Settings) error {
			cfg.CodexFastModes = map[string]string{"plus@example.com": mode}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		b := `{"model":"gpt-6-luna","input":"ping","stream":true,"service_tier":"priority"}`
		req := httptest.NewRequest("POST", CodexPath+"/responses", strings.NewReader(b))
		req.Header.Set("Authorization", "Bearer chatgpt-token")
		req.Header.Set("chatgpt-account-id", "acct-plus")
		req.Header.Set("User-Agent", "codex_cli_rs/0.177.4")
		s.codexUpstreamOn(rec, req, "/responses", []byte(b), nil)
		want := "acct-plus:priority"
		if mode == "off" {
			want = "acct-plus:"
		}
		tries := s.trace.routes[len(s.trace.routes)-1].Tries
		if !tries[0].TierKnown || tries[0].Tier != strings.TrimPrefix(want, "acct-plus:") {
			t.Fatalf("relay %s recorded %q", mode, tries[0].Tier)
		}
		if got := strings.Join(tried(), ","); got != want || rec.Code != 200 {
			t.Fatalf("%s got %q want %q HTTP %d", mode, got, want, rec.Code)
		}
	}
}

func TestAccountFastTiers(t *testing.T) {
	tierLogins(t, "pro", nil, nil)
	a := &provider.Account{Agent: "codex", User: "pro@example.com"}
	for _, mode := range []string{"on", "off", ""} {
		if err := settings.Edit(func(cfg *settings.Settings) error { cfg.CodexFastModes = map[string]string{a.User: mode}; return nil }); err != nil {
			t.Fatal(err)
		}
		for _, tier := range []string{"flex", "future", "ultrafast", "priority", "default", "auto", ""} {
			body := []byte(fmt.Sprintf(`{"model":"gpt-6-luna","service_tier":"%s"}`, tier))
			got, managed := codexAccountFast(a, body)
			want := tier
			if mode == "on" && (tier == "" || tier == "auto" || tier == "default") {
				want = "priority"
			}
			if mode == "off" && (tier == "priority" || tier == "ultrafast") {
				want = ""
			}
			if bodyTier(provider.Responses, got) != want || managed != (mode == "on" && want == "priority") {
				t.Errorf("%s %s -> %s managed=%v", mode, tier, got, managed)
			}
		}
	}
}
func TestAccountFastRefusal(t *testing.T) {
	for _, relay := range []bool{false, true} {
		for _, status := range []int{400, 422} {
			t.Run(fmt.Sprintf("relay=%t/status=%d", relay, status), func(t *testing.T) {
				tried := tierLoginsWithRefusal(t, "team", nil, nil, status)
				if err := settings.Edit(func(cfg *settings.Settings) error {
					cfg.CodexFastModes = map[string]string{"plus@example.com": "on"}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				s := New()
				b := []byte(`{"model":"gpt-6-luna","input":"ping","stream":true}`)
				req := httptest.NewRequest("POST", CodexPath+"/responses", strings.NewReader(string(b)))
				req.Header.Set("Authorization", "Bearer chatgpt-token")
				req.Header.Set("chatgpt-account-id", "acct-plus")
				req.Header.Set("User-Agent", "codex_cli_rs/0.177.4")
				rec := httptest.NewRecorder()
				if relay {
					s.codexUpstreamOn(rec, req, "/responses", b, nil)
				} else {
					s.Handler().ServeHTTP(rec, req)
				}
				if got := strings.Join(tried(), ","); got != "acct-plus:priority,acct-plus:" || rec.Code != 200 {
					t.Fatalf("got %s HTTP %d", got, rec.Code)
				}
				tries := s.trace.routes[len(s.trace.routes)-1].Tries
				if len(tries) != 1 || tries[0].Tier != "" || !tries[0].TierKnown {
					t.Fatal("stale priority after downgrade")
				}
			})
		}
	}
	msg := `{"error":{"message":"Unsupported parameter: 'temperature'."}}`
	for _, code := range []int{400, 422, 429, 502} {
		resp := &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(msg))}
		if accountFastRefused(resp) {
			t.Fatal("unrelated error retried")
		}
		if got, _ := io.ReadAll(resp.Body); string(got) != msg {
			t.Fatal("lost upstream error")
		}
	}
}
