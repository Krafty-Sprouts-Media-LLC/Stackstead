// Command stackstead is the command-line tool for Stackstead:
//
//	stackstead login --url https://panel.example.com --token ss_p_...
//	stackstead deploy --tag v2.3.1 [--target <id>] [--no-wait]
//	stackstead db connect <database> [--port 5432]
//
// deploy is the same call CI makes; in CI it reads STACKSTEAD_URL and
// STACKSTEAD_TOKEN (a deploy token) from the environment. db connect opens
// a local port that reaches a managed database through a tunnel, for tools
// such as psql, Claude Code or Cursor.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

// Version is set at build time.
var Version = "dev"

// app is everything the commands touch, so tests can replace it.
type app struct {
	stdout, stderr io.Writer
	getenv         func(string) string
	configDir      string
	client         *http.Client
}

func main() {
	dir, _ := os.UserConfigDir()
	a := &app{stdout: os.Stdout, stderr: os.Stderr, getenv: os.Getenv, configDir: dir, client: &http.Client{Timeout: 0}}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, a, os.Args[1:]))
}

const usage = `Usage:
  stackstead login --url https://panel.example.com --token ss_p_...
  stackstead deploy --tag v2.3.1 [--target <deploy group or service id>] [--no-wait]
  stackstead db connect <database> [--port 5432]
  stackstead version
Create a token in the dashboard: Settings, API tokens.`

// run runs one command and returns the exit code: 0 done, 1 failed, 2 used wrongly.
func run(ctx context.Context, a *app, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(a.stderr, usage)
		return 2
	}
	switch args[0] {
	case "login":
		return a.login(ctx, args[1:])
	case "deploy":
		return a.deploy(ctx, args[1:])
	case "db":
		if len(args) > 1 && args[1] == "connect" {
			return a.dbConnect(ctx, args[2:])
		}
	case "version", "--version":
		_, _ = fmt.Fprintln(a.stdout, "stackstead", Version)
		return 0
	}
	_, _ = fmt.Fprintln(a.stderr, usage)
	return 2
}

// config is what login saves.
type config struct {
	URL         string `json:"url"`
	Token       string `json:"token"`
	WorkspaceID string `json:"workspaceId"`
	Email       string `json:"email,omitempty"`
}

func (a *app) configPath() string { return filepath.Join(a.configDir, "stackstead", "config.json") }

func saveConfig(a *app, c config) error {
	if err := os.MkdirAll(filepath.Dir(a.configPath()), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(a.configPath(), b, 0o600) // the token is a secret
}

// settings reads the environment first (CI), then the saved login.
func (a *app) settings() (config, error) {
	var c config
	if b, err := os.ReadFile(a.configPath()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if v := a.getenv("STACKSTEAD_URL"); v != "" {
		c.URL = v
	}
	if v := a.getenv("STACKSTEAD_TOKEN"); v != "" {
		c.Token = v
	}
	if c.URL == "" || c.Token == "" {
		return c, errors.New("not signed in: run stackstead login --url <dashboard address> --token <token>, or set STACKSTEAD_URL and STACKSTEAD_TOKEN")
	}
	c.URL = strings.TrimRight(c.URL, "/")
	return c, nil
}

// apiError reads the message from an error answer.
func apiError(res *http.Response) string {
	var e struct {
		Error struct{ Message, Detail string }
	}
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
		msg := e.Error.Message
		if e.Error.Detail != "" {
			msg += " " + e.Error.Detail
		}
		return msg
	}
	return fmt.Sprintf("the control server answered %s", res.Status)
}

// call makes one API request and decodes a JSON answer into out.
func (a *app) call(ctx context.Context, c config, method, path string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach %s: %w", c.URL, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 {
		return &httpError{status: res.StatusCode, msg: apiError(res)}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

func (a *app) login(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	url := fs.String("url", "", "the dashboard address, for example https://panel.example.com")
	token := fs.String("token", "", "a personal API token (Settings, API tokens)")
	if err := fs.Parse(args); err != nil || *url == "" || *token == "" {
		_, _ = fmt.Fprintln(a.stderr, "Usage: stackstead login --url https://panel.example.com --token ss_p_...")
		return 2
	}
	c := config{URL: strings.TrimRight(*url, "/"), Token: *token}
	var who struct {
		WorkspaceID string `json:"workspaceId"`
		Email       string `json:"email"`
		Scope       string `json:"scope"`
	}
	if err := a.call(ctx, c, http.MethodGet, "/api/v1/whoami", nil, &who); err != nil {
		_, _ = fmt.Fprintln(a.stderr, "Could not sign in:", err)
		return 1
	}
	c.WorkspaceID, c.Email = who.WorkspaceID, who.Email
	if err := saveConfig(a, c); err != nil {
		_, _ = fmt.Fprintln(a.stderr, "Could not save the login:", err)
		return 1
	}
	_, _ = fmt.Fprintf(a.stdout, "Signed in to %s as %s. Saved in %s.\n", c.URL, who.Email, a.configPath())
	return 0
}

func (a *app) deploy(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("deploy", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	tag := fs.String("tag", "", "the image tag to deploy, for example v2.3.1")
	target := fs.String("target", "", "the deploy group or service (a deploy token knows its own)")
	noWait := fs.Bool("no-wait", false, "start the deploy and return without waiting for it")
	if err := fs.Parse(args); err != nil || *tag == "" {
		_, _ = fmt.Fprintln(a.stderr, "Usage: stackstead deploy --tag v2.3.1 [--target <id>] [--no-wait]")
		return 2
	}
	c, err := a.settings()
	if err != nil {
		_, _ = fmt.Fprintln(a.stderr, err)
		return 2
	}
	body := map[string]any{"tag": *tag}
	if *target != "" {
		body["target"] = *target
	}
	path := "/api/v1/deploy"
	if *noWait {
		path += "?wait=false"
	}
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+path, strings.NewReader(string(b)))
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	if run := a.ciRun(); run != "" {
		req.Header.Set("X-Stackstead-CI-Run", run)
	}
	_, _ = fmt.Fprintf(a.stdout, "Deploying %s...\n", *tag)
	res, err := a.client.Do(req) // waits as long as the deploy (the server stops at 30 minutes)
	if err != nil {
		_, _ = fmt.Fprintln(a.stderr, "Could not reach the control server:", err)
		return 1
	}
	defer func() { _ = res.Body.Close() }()
	var out struct {
		Status, Tag, URL, Message string
		Error                     struct{ Code, Message, Detail string }
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	_ = json.Unmarshal(raw, &out)
	switch {
	case res.StatusCode == http.StatusOK:
		_, _ = fmt.Fprintf(a.stdout, "Deployed %s. %s\n", out.Tag, out.URL)
		return 0
	case res.StatusCode == http.StatusAccepted:
		msg := "The deploy started."
		if out.Message != "" {
			msg = out.Message
		}
		_, _ = fmt.Fprintf(a.stdout, "%s %s\n", msg, out.URL)
		return 0
	case out.Error.Code == "deploy_running":
		// Another deploy is under way (#1341): nothing was started, so it
		// is not "failed"; the link is the running one. Still exit 1, so
		// the CI step can be run again.
		_, _ = fmt.Fprintf(a.stderr, "Not started: %s %s\n", out.Error.Message, out.URL)
	case out.Error.Message != "":
		_, _ = fmt.Fprintf(a.stderr, "The deploy failed: %s %s %s\n", out.Error.Message, out.Error.Detail, out.URL)
	default:
		_, _ = fmt.Fprintf(a.stderr, "The deploy failed: the control server answered %s.\n", res.Status)
	}
	return 1
}

// ciRun is the link to the CI run, when running in GitHub Actions.
func (a *app) ciRun() string {
	if a.getenv("GITHUB_RUN_ID") == "" {
		return ""
	}
	return a.getenv("GITHUB_SERVER_URL") + "/" + a.getenv("GITHUB_REPOSITORY") + "/actions/runs/" + a.getenv("GITHUB_RUN_ID")
}
