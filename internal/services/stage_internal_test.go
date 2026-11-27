// #714: a part names the Dockerfile stage it builds.
package services

import "testing"

func TestCheckGitStage(t *testing.T) {
	g, err := checkGit(GitSource{Dockerfile: "Dockerfile", Target: " worker "})
	if err != nil || g.Target != "worker" {
		t.Fatalf("a stage name = %+v %v", g.Target, err)
	}
	if _, err := checkGit(GitSource{Dockerfile: "Dockerfile", Target: "worker; rm -rf"}); err == nil {
		t.Fatal("a stage name with a space and a semicolon was taken")
	}
	if g, err := checkGit(GitSource{Dockerfile: "Dockerfile"}); err != nil || g.Target != "" {
		t.Fatalf("no stage = %+v %v", g.Target, err)
	}
}
