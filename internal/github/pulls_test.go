package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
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

// Decision 0014, "Who is trusted" [R5]: only an owner's or member's pull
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
