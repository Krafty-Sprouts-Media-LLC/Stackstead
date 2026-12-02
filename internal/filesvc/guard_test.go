// Tests for the Files guards (#1234): a refusal's code reaches the API, an
// upload asks before replacing and fits the disk, and a helper that does not
// keep the guards gets no change.
package filesvc

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestARefusalKeepsItsCode(t *testing.T) {
	jobs := &fakeJobs{res: proto.JobResult{OK: false, Message: "a.txt changed since you opened it.",
		Files: &proto.FilesResult{Error: "a.txt changed since you opened it.", Code: proto.FilesChanged}}}
	_, err := Run(context.Background(), jobs, target(false), proto.FilesJob{Op: proto.FilesWrite, Path: "a.txt"})
	var re *RefusedError
	if !errors.As(err, &re) || re.Code != proto.FilesChanged || re.Message != "a.txt changed since you opened it." {
		t.Fatalf("err = %#v, want a RefusedError %q", err, proto.FilesChanged)
	}
}

func TestASecretRefusalIsForbidden(t *testing.T) {
	jobs := &fakeJobs{res: proto.JobResult{OK: false, Message: "site holds site/.env",
		Files: &proto.FilesResult{Error: "site holds site/.env", Code: proto.FilesSecret}}}
	_, err := Run(context.Background(), jobs, target(false), proto.FilesJob{Op: proto.FilesDelete, Path: "site"})
	var fe *ForbiddenError
	if !errors.As(err, &fe) || fe.Message != "site holds site/.env" {
		t.Fatalf("err = %#v, want a ForbiddenError with the helper's words", err)
	}
}

// guardHelper is a fake helper whose stat answers entry (nil: no such name)
// and free, and that says in its hello whether it keeps the guards.
type guardHelper struct {
	*fakeHelper
	guards bool
}

func (g guardHelper) Hello(uuid.UUID) (proto.Hello, bool) {
	return proto.Hello{Caps: &proto.HelperCaps{InWindow: true, FilesGuard: g.guards}}, true
}

func newGuardHelper(guards bool, entry *proto.FileEntry, free int64, puts *[]proto.FilesJob) guardHelper {
	return guardHelper{guards: guards, fakeHelper: newFake(func(_ *fakeHelper, j proto.Job) proto.JobResult {
		if j.Files.Op == proto.FilesStat {
			fr := &proto.FilesResult{Free: free}
			if entry != nil {
				fr.Entries = []proto.FileEntry{*entry}
			}
			return proto.JobResult{ID: j.ID, OK: true, Files: fr}
		}
		*puts = append(*puts, *j.Files)
		return proto.JobResult{ID: j.ID, OK: true}
	})}
}

func sendUpload(h guardHelper, size int, replace bool) error {
	tr := &Transport{Jobs: h, Starter: h, Hub: h, Streams: NewStreams()}
	return tr.Upload(context.Background(), target(false), "a.txt", int64(size), bytes.NewReader(make([]byte, size)), replace)
}

func TestUploadAsksBeforeReplacing(t *testing.T) {
	var puts []proto.FilesJob
	h := newGuardHelper(true, &proto.FileEntry{Name: "a.txt", Kind: "file", Size: 3}, 100<<30, &puts)
	var re *RefusedError
	if err := sendUpload(h, 10, false); !errors.As(err, &re) || re.Code != proto.FilesExists {
		t.Fatalf("upload over a.txt without Replace: err = %v, want a refusal %q", err, proto.FilesExists)
	}
	if len(puts) != 0 {
		t.Fatalf("the refused upload still reached the helper: %+v", puts)
	}
	if err := sendUpload(h, 10, true); err != nil {
		t.Fatalf("upload with Replace: %v", err)
	}
	if len(puts) != 1 || !puts[0].Replace {
		t.Errorf("put jobs = %+v, want one with Replace", puts)
	}
}

func TestUploadOfANewNameDoesNotSayReplace(t *testing.T) {
	var puts []proto.FilesJob
	h := newGuardHelper(true, nil, 100<<30, &puts)
	if err := sendUpload(h, 10, false); err != nil {
		t.Fatal(err)
	}
	if len(puts) != 1 || puts[0].Replace {
		t.Errorf("put jobs = %+v, want one without Replace", puts)
	}
}

func TestUploadRefusesWhatTheDiskCannotHold(t *testing.T) {
	var puts []proto.FilesJob
	h := newGuardHelper(true, nil, proto.FilesUploadMargin+5, &puts)
	var re *RefusedError
	if err := sendUpload(h, 10, false); !errors.As(err, &re) || re.Code != proto.FilesNoRoom {
		t.Fatalf("err = %v, want a refusal %q", err, proto.FilesNoRoom)
	}
	if len(puts) != 0 {
		t.Error("an upload that does not fit reached the helper")
	}
}

func TestAHelperWithoutGuardsGetsNoChange(t *testing.T) {
	var puts []proto.FilesJob
	h := newGuardHelper(false, nil, 100<<30, &puts)
	err := sendUpload(h, 10, false)
	if err == nil || !strings.Contains(err.Error(), "Update this server's helper") {
		t.Fatalf("upload to an older helper: err = %v, want the update words", err)
	}
	if len(puts) != 0 {
		t.Error("an older helper got an upload")
	}
	if err := Guarded(h, uuid.New()); err == nil {
		t.Error("Guarded passed a helper without FilesGuard")
	}
	if err := Guarded(newGuardHelper(true, nil, 0, &puts), uuid.New()); err != nil {
		t.Errorf("Guarded refused a helper with FilesGuard: %v", err)
	}
}

// A code this server does not know is only words, never a status of its own.
func TestAnUnknownRefusalCodeIsOnlyWords(t *testing.T) {
	jobs := &fakeJobs{res: proto.JobResult{OK: false, Message: "no",
		Files: &proto.FilesResult{Error: "no", Code: "teapot"}}}
	_, err := Run(context.Background(), jobs, target(false), proto.FilesJob{Op: proto.FilesMkdir, Path: "a"})
	var re *RefusedError
	if errors.As(err, &re) {
		t.Fatalf("err = %#v, want plain invalid input", err)
	}
}
