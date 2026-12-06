package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func pr(head *int64, base int64, userType, assoc string) PullRequest {
	var p PullRequest
	p.Base.Repo.ID = base
	if head != nil {
		p.Head.Repo = &struct {
			ID int64 `json:"id"`
		}{*head}
	}
	p.User.Type = userType
	p.AuthorAssociation = assoc
	return p
}

// Decision 0019, "Who is trusted" [R5]: only an owner's or member's pull
// request from the repository itself is inside.
func TestPullRequest_Outside(t *testing.T) {
	same, fork := int64(7), int64(9)
	for _, c := range []struct {
		p    PullRequest
		out  bool
		says string
	}{
		{pr(&same, 7, "User", "OWNER"), false, ""},
		{pr(&same, 7, "User", "MEMBER"), false, ""},
		{pr(&fork, 7, "User", "OWNER"), true, "from a fork"},
		{pr(nil, 7, "User", "OWNER"), true, "its fork was deleted"},
		{pr(&same, 7, "Bot", "MEMBER"), true, "from a bot"},
		{pr(&same, 7, "User", "COLLABORATOR"), true, "from outside"},
		{pr(&same, 7, "User", "CONTRIBUTOR"), true, "from outside"},
		{pr(&same, 7, "User", "FIRST_TIME_CONTRIBUTOR"), true, "from outside"},
		{pr(&same, 7, "User", "NONE"), true, "from outside"},
		{pr(&same, 7, "User", ""), true, "from outside"},
	} {
		if out, says := c.p.Outside(); out != c.out || says != c.says {
			t.Errorf("%+v: outside %v %q, want %v %q", c.p, out, says, c.out, c.says)
		}
	}
}

// A pull request is read by the repository's id, so a renamed or moved
// repository is still found.
func TestPull_ReadsByRepositoryID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repositories/7/pulls/12" || r.Header.Get("Authorization") != "token t" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"number":12,"state":"open","title":"Cart","base":{"ref":"main","repo":{"id":7,"full_name":"acme/shop","private":true}},
			"head":{"sha":"abc","repo":{"id":7}},"user":{"login":"ada","type":"User"},"author_association":"MEMBER"}`))
	}))
	defer srv.Close()
	p, err := (&Client{API: srv.URL}).Pull(context.Background(), "t", 7, 12)
	if err != nil || p.Number != 12 || p.Head.SHA != "abc" || p.Base.Ref != "main" || !p.Base.Repo.Private || p.Head.Repo == nil {
		t.Fatalf("%+v %v", p, err)
	}
	if out, _ := p.Outside(); out {
		t.Fatal("a member's pull request from the repository is outside")
	}
}

// The daily check lists every page, by the repository's id; an unchanged
// list answers 304 to its etag, and an etag is kept only for one page.
func TestOpenPulls_PagesAndETag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token t" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path + "?" + r.URL.RawQuery {
		case "/repositories/7/pulls?state=open&per_page=100&page=1":
			if r.Header.Get("If-None-Match") == `"e1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"e1"`)
			_, _ = w.Write([]byte(`[{"number":12,"head":{"sha":"a1"},"base":{"ref":"main"}}]`))
		case "/repositories/8/pulls?state=open&per_page=100&page=1":
			w.Header().Set("ETag", `"e2"`)
			w.Header().Set("Link", `<x?page=2>; rel="next"`)
			_, _ = w.Write([]byte(`[{"number":1,"head":{"sha":"b1"},"base":{"ref":"main"}}]`))
		case "/repositories/8/pulls?state=open&per_page=100&page=2":
			_, _ = w.Write([]byte(`[{"number":2,"head":{"sha":"b2"},"base":{"ref":"dev"}}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &Client{API: srv.URL, HTTP: srv.Client()}
	list, etag, unchanged, err := c.OpenPulls(context.Background(), "t", 7, "")
	if err != nil || unchanged || etag != `"e1"` || len(list) != 1 || list[0].Number != 12 || list[0].Head.SHA != "a1" || list[0].Base.Ref != "main" {
		t.Fatalf("one page: %+v %q %v %v", list, etag, unchanged, err)
	}
	if list, etag, unchanged, err = c.OpenPulls(context.Background(), "t", 7, `"e1"`); err != nil || !unchanged || etag != `"e1"` || list != nil {
		t.Fatalf("unchanged: %+v %q %v %v", list, etag, unchanged, err)
	}
	list, etag, _, err = c.OpenPulls(context.Background(), "t", 8, "")
	if err != nil || etag != "" || len(list) != 2 || list[1].Number != 2 || list[1].Base.Ref != "dev" {
		t.Fatalf("two pages: %+v %q %v", list, etag, err)
	}
}

// GitHub's rate limit is told apart from other refusals, with when it
// lifts, so the daily check never reads it as "closed".
func TestOpenPulls_RateLimit(t *testing.T) {
	reset := time.Now().Add(20 * time.Minute).Truncate(time.Second)
	for _, c := range []struct {
		name    string
		status  int
		headers map[string]string
		limited bool
	}{
		{"remaining 0", 403, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": strconv.FormatInt(reset.Unix(), 10)}, true},
		{"retry after", 429, map[string]string{"Retry-After": "60"}, true},
		{"secondary 403", 403, map[string]string{"Retry-After": "30"}, true},
		{"forbidden", 403, nil, false},
		{"not found", 404, nil, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for k, v := range c.headers {
				w.Header().Set(k, v)
			}
			http.Error(w, `{"message":"no"}`, c.status)
		}))
		cl := &Client{API: srv.URL, HTTP: srv.Client()}
		_, _, _, err := cl.OpenPulls(context.Background(), "t", 7, "")
		srv.Close()
		until, limited := RateLimited(err)
		if err == nil || limited != c.limited {
			t.Fatalf("%s: %v limited %v", c.name, err, limited)
		}
		if c.name == "remaining 0" && !until.Equal(reset) {
			t.Fatalf("%s: until %v, want %v", c.name, until, reset)
		}
		if limited && !until.After(time.Now()) {
			t.Fatalf("%s: until %v is not ahead", c.name, until)
		}
	}
}

// The one preview comment: written, then edited by its id; one deleted on
// GitHub is written anew.
func TestPreviewComment_WriteEditAndRewrite(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch r.Method + " " + r.URL.Path {
		case "POST /repositories/7/issues/12/comments":
			_, _ = w.Write([]byte(`{"id":501}`))
		case "PATCH /repositories/7/issues/comments/501":
			_, _ = w.Write([]byte(`{"id":501}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &Client{API: srv.URL, HTTP: srv.Client()}
	if id, err := c.PreviewComment(context.Background(), "t", 7, 12, 0, "a"); err != nil || id != 501 {
		t.Fatalf("write: %d %v", id, err)
	}
	if id, err := c.PreviewComment(context.Background(), "t", 7, 12, 501, "b"); err != nil || id != 501 {
		t.Fatalf("edit: %d %v", id, err)
	}
	if id, err := c.PreviewComment(context.Background(), "t", 7, 12, 499, "c"); err != nil || id != 501 {
		t.Fatalf("rewrite: %d %v", id, err)
	}
	want := []string{"POST /repositories/7/issues/12/comments", "PATCH /repositories/7/issues/comments/501",
		"PATCH /repositories/7/issues/comments/499", "POST /repositories/7/issues/12/comments"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("calls %v", calls)
	}
}
