// Renovate keeps dependencies up to date with pull requests (#90). Versions
// pinned in code (Caddy, the current Docker Engine, the Go toolchain for
// container tests) are found with regular expressions in renovate.json; this
// test fails when one of them no longer matches its file, so a moved pin is
// noticed instead of silently left behind.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type renovateConfig struct {
	CustomManagers []struct {
		CustomType   string   `json:"customType"`
		ManagerPaths []string `json:"managerFilePatterns"`
		MatchStrings []string `json:"matchStrings"`
		DepName      string   `json:"depNameTemplate"`
		Datasource   string   `json:"datasourceTemplate"`
	} `json:"customManagers"`
	PackageRules []struct {
		MatchDepNames     []string `json:"matchDepNames"`
		MinimumReleaseAge string   `json:"minimumReleaseAge"`
		MatchUpdateTypes  []string `json:"matchUpdateTypes"`
		GroupName         string   `json:"groupName"`
	} `json:"packageRules"`
}

func TestRenovate_EveryPinIsFound(t *testing.T) {
	root := filepath.Join("..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "renovate.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c renovateConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatalf("renovate.json: %v", err)
	}
	// The pins that must be kept up to date, by file.
	want := map[string]string{
		"internal/agent/proxy.go":             "caddy",
		"internal/install/install-control.sh": "caddy",
		"internal/servers/docker.go":          "docker",
		"internal/agent/builder.go":           "moby/buildkit",
		"internal/agent/restic.go":            "restic/restic",
		"internal/backups/localrestic.go":     "restic/restic",
		"internal/agent/walg.go":              "wal-g/wal-g",
	}
	found := map[string]bool{}
	for _, m := range c.CustomManagers {
		for _, pattern := range m.ManagerPaths {
			path := strings.Trim(pattern, "/")
			path = strings.TrimPrefix(path, "^")
			path = strings.TrimSuffix(path, "$")
			path = strings.ReplaceAll(path, `\.`, ".")
			b, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				t.Fatalf("%s names %s, which cannot be read: %v", m.DepName, path, err)
			}
			for _, ms := range m.MatchStrings {
				re, err := regexp.Compile(ms)
				if err != nil {
					t.Fatalf("%s: %v", ms, err)
				}
				got := re.FindStringSubmatch(string(b))
				if got == nil || got[re.SubexpIndex("currentValue")] == "" {
					t.Errorf("%s: %q finds no version in %s", m.DepName, ms, path)
					continue
				}
				found[path+" "+m.DepName] = true
			}
		}
	}
	for path, dep := range want {
		if !found[path+" "+dep] {
			t.Errorf("renovate.json does not keep %s in %s up to date", dep, path)
		}
	}
	// New Caddy versions wait 7 days (decision 0009).
	held := false
	for _, r := range c.PackageRules {
		for _, d := range r.MatchDepNames {
			if d == "caddy" && r.MinimumReleaseAge == "7 days" {
				held = true
			}
		}
	}
	if !held {
		t.Error("renovate.json does not hold new Caddy versions back 7 days")
	}
	// So do WAL-G's, which runs inside every PITR database (#709).
	held = false
	for _, r := range c.PackageRules {
		if slices.Contains(r.MatchDepNames, "wal-g/wal-g") && r.MinimumReleaseAge == "7 days" {
			held = true
		}
	}
	if !held {
		t.Error("renovate.json does not hold new WAL-G versions back 7 days")
	}
}
