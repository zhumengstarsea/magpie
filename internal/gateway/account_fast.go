package gateway

import (
	"bytes"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// Apply only to the selected login's final wire body. The input to a retry
// and the order, affinity and eligibility of the accounts stay unchanged.
func codexAccountFast(a *provider.Account, body []byte) ([]byte, bool) {
	if a == nil || a.Agent != "codex" || a.User == "" {
		return body, false
	}
	mode := settings.Load().CodexFastModes[strings.ToLower(strings.TrimSpace(a.User))]
	if mode == "" || !strings.HasPrefix(modelOf(body), "gpt-") {
		return body, false
	}
	tier := bodyTier(provider.Responses, body)
	switch mode {
	case "off":
		if tier == "priority" || tier == "fast" || tier == "ultrafast" {
			return withoutTopMember(body, tierField), false
		}
	case "on":
		// Keep explicit Ultrafast, Flex and future tiers intact.
		switch tier {
		case "", "auto", "default", "priority":
		default:
			return body, false
		}
		if tiers, known := a.Tiers(modelOf(body)); known && !slices.Contains(tiers, "priority") {
			if tier == "priority" {
				return withoutTopMember(body, tierField), false
			}
			return body, false
		}
		if tier == "priority" {
			return body, true
		}
		return withFields(body, map[string]any{tierField: "priority"}), true
	}
	return body, false
}

// Only retry explicit parameter refusals. Preserve unrelated replies, including
// their unread tail, for the normal error and retry handlers.
func accountFastRefused(res *http.Response) bool {
	if res == nil || !badRequest(res.StatusCode) || res.Body == nil {
		return false
	}
	orig := res.Body
	msg, err := io.ReadAll(io.LimitReader(orig, 1<<20))
	var fault any
	if decodeJSON(msg, &fault) != nil {
		fault = string(msg)
	}
	if err == nil && unsupportedOptionalField(fault, tierField) {
		orig.Close()
		return true
	}
	res.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(msg), orig), orig}
	return false
}
