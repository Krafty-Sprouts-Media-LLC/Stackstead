// Package assistant is the AI assistant in the dashboard (Phase 7, second
// part; design 2026-11-20-phase-7-assistant): it answers a person's question
// with the read-only investigation tools, run as that person, on the
// workspace's own provider key, within a monthly cap. This file is its
// settings: on or off, the provider, the model, the sealed key, the cap, and
// the installation switch.
package assistant

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// Providers.
const (
	Anthropic  = "anthropic"
	OpenRouter = "openrouter"
)

// Models offered per provider; the first is the default (the owner's
// choice, 2026-11-20: Sonnet by default, Haiku the cheapest, Opus the deepest).
var Models = map[string][]string{
	Anthropic:  {"claude-sonnet-5-5", "claude-haiku-5-5", "claude-opus-5-5"},
	OpenRouter: {"anthropic/claude-sonnet-5.5", "anthropic/claude-haiku-5.5", "anthropic/claude-opus-5.5"},
}

// DefaultCapCents is the monthly cap a workspace starts with: $20.
const DefaultCapCents = 2000

// Settings are a workspace's assistant settings. They never hold the key.
type Settings struct {
	On             bool   `json:"on"`
	Provider       string `json:"provider"`
	Model          string `json:"model"`
	CapCents       int    `json:"capCents"`
	KeySet         bool   `json:"keySet"`
	InstallationOn bool   `json:"installationOn"`
}

// Usable reports whether people can ask now (switches only; the cap is
// checked separately).
func (s Settings) Usable() bool { return s.On && s.InstallationOn && s.KeySet }

// keyAAD names a workspace's sealed key.
func keyAAD(ws uuid.UUID) string { return "assistant-key:" + ws.String() }

// LoadSettings reads a workspace's settings and the installation switch.
func LoadSettings(ctx context.Context, q db.Querier, ws uuid.UUID) (Settings, error) {
	var s Settings
	err := q.QueryRow(ctx, `select w.assistant_on, w.assistant_provider, w.assistant_model, w.assistant_cap_cents,
			w.assistant_key_sealed is not null, i.assistant_enabled
		from workspaces w, instance i where w.id = $1 and i.id = 1`, ws).
		Scan(&s.On, &s.Provider, &s.Model, &s.CapCents, &s.KeySet, &s.InstallationOn)
	return s, err
}

// ErrNoKey is a workspace with no key saved.
var ErrNoKey = errors.New("no assistant key is saved for this workspace")

// OpenKey returns a workspace's provider key, for calling the provider only.
func OpenKey(ctx context.Context, q db.Querier, box *secrets.Box, ws uuid.UUID) (string, error) {
	var sealed []byte
	if err := q.QueryRow(ctx, `select assistant_key_sealed from workspaces where id = $1`, ws).Scan(&sealed); err != nil {
		return "", err
	}
	if len(sealed) == 0 {
		return "", ErrNoKey
	}
	b, err := box.Open(sealed, keyAAD(ws))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// knownModel reports whether model is offered for provider.
func knownModel(provider, model string) bool {
	ms, ok := Models[provider]
	return ok && slices.Contains(ms, model)
}
