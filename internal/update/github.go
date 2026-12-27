package update

// Reading releases from GitHub (#2496): the repository is public, so an
// installation needs no storage and no key. Every file is checked against
// the release's signed manifest, and every list of versions against its own
// signature, exactly as from a storage: GitHub is not trusted either.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Repository is where Stackstead's releases are.
const Repository = "Krafty-Sprouts-Media-LLC/Stackstead"

// ChannelAsset is the name of a channel's list among a release's files, with
// its extension (.json or .sig). A release's list holds every version up to
// it, so the newest release's list is the channel.
func ChannelAsset(channel, ext string) string { return "channel-" + channel + ext }

// githubSource reads the same paths a storage has, from GitHub's releases.
type githubSource struct {
	client   *http.Client
	web, api string // https://github.com and https://api.github.com, without a slash
	repo     string
}

// NewGitHubSource reads the releases of repo from GitHub.
func NewGitHubSource(repo string) Source {
	return NewGitHubSourceAt(&http.Client{Timeout: 10 * time.Minute}, "https://github.com", "https://api.github.com", repo)
}

// NewGitHubSourceAt is NewGitHubSource with other addresses, for tests.
func NewGitHubSourceAt(c *http.Client, web, api, repo string) Source {
	return &githubSource{client: c, web: web, api: api, repo: repo}
}

var (
	channelPath = regexp.MustCompile(`^channels/(final|rc)(\.json|\.sig)$`)
	filePath    = regexp.MustCompile(`^releases/(v[0-9A-Za-z.-]+)/([0-9A-Za-z._-]+)$`)
)

// Get reads channels/<channel>.json or .sig, or releases/<version>/<file>.
func (s *githubSource) Get(ctx context.Context, path string) ([]byte, error) {
	if m := channelPath.FindStringSubmatch(path); m != nil {
		asset := ChannelAsset(m[1], m[2])
		if m[1] == "final" {
			// GitHub's "latest" is the newest release that is not a pre-release.
			return s.read(ctx, s.web+"/"+s.repo+"/releases/latest/download/"+asset)
		}
		tag, err := s.newest(ctx)
		if err != nil {
			return nil, err
		}
		return s.file(ctx, tag, asset)
	}
	if m := filePath.FindStringSubmatch(path); m != nil {
		return s.file(ctx, m[1], m[2])
	}
	return nil, fmt.Errorf("%s is not a release file", path)
}

func (s *githubSource) file(ctx context.Context, tag, name string) ([]byte, error) {
	return s.read(ctx, s.web+"/"+s.repo+"/releases/download/"+url.PathEscape(tag)+"/"+url.PathEscape(name))
}

// newest is the newest release's tag, pre-releases included.
func (s *githubSource) newest(ctx context.Context) (string, error) {
	body, err := s.read(ctx, s.api+"/repos/"+s.repo+"/releases?per_page=30")
	if err != nil {
		return "", err
	}
	var list []struct {
		Tag   string `json:"tag_name"`
		Draft bool   `json:"draft"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return "", errors.New("GitHub's list of releases could not be read")
	}
	var best Version
	tag := ""
	for _, r := range list {
		v, err := ParseVersion(r.Tag)
		if err != nil || r.Draft {
			continue
		}
		if tag == "" || best.Less(v) {
			best, tag = v, r.Tag
		}
	}
	if tag == "" {
		return "", errors.New("GitHub has no release")
	}
	return tag, nil
}

func (s *githubSource) read(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "stackstead")
	res, err := s.client.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) { // without the address GitHub sends to, which is long and signed
			return nil, fmt.Errorf("GitHub did not answer: %w", u.Err)
		}
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("GitHub has no %s", address[strings.LastIndex(address, "/")+1:])
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GitHub answered %s", res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxObject+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxObject {
		return nil, errors.New("the file is larger than a release file can be")
	}
	return b, nil
}
