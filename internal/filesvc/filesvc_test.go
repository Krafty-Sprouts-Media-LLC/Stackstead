// Tests for the control server's Files rules with a fake helper: rights,
// read-only volumes, refusals and offline servers (issue #815).
package filesvc

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/files"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeJobs answers every file job with res, or fails as the server being offline.
type fakeJobs struct {
	res     proto.JobResult
	offline bool
	seen    []proto.FilesJob
}

func (f *fakeJobs) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	if f.offline {
		return proto.JobResult{}, errors.New("not connected")
	}
	if j.Files != nil {
		f.seen = append(f.seen, *j.Files)
	}
	r := f.res
	r.ID, r.Step, r.OK = j.ID, string(j.Kind), r.OK || r.Message == ""
	return r, nil
}

func target(readOnly bool) Target {
	return Target{Server: uuid.New(), Name: "data", Volume: "ss-vol-x-data", Path: "/data", ReadOnly: readOnly}
}

func TestListOpenToViewers(t *testing.T) {
	jobs := &fakeJobs{res: proto.JobResult{Files: &proto.FilesResult{Entries: []proto.FileEntry{{Name: ".env", Kind: "file"}}}}}
	r, p, err := List(context.Background(), jobs, target(false), tenancy.RoleViewer, "")
	if err != nil {
		t.Fatalf("viewer List: %v", err)
	}
	if p != "" || len(r.Entries) != 1 {
		t.Errorf("List = %q, %+v", p, r)
	}
	if len(jobs.seen) != 1 || jobs.seen[0].Op != proto.FilesList || jobs.seen[0].Volume != "ss-vol-x-data" {
		t.Errorf("job = %+v", jobs.seen)
	}
}

func TestReadRefusesPlainFileForViewer(t *testing.T) {
	jobs := &fakeJobs{}
	_, err := Read(context.Background(), jobs, target(false), tenancy.RoleViewer, "index.html")
	if !errors.Is(err, actions.ErrForbidden) {
		t.Errorf("err = %v, want ErrForbidden", err)
	}
	if len(jobs.seen) != 0 {
		t.Error("a refused read still reached the helper")
	}
}

func TestSecretNeedsAdminToOpen(t *testing.T) {
	jobs := &fakeJobs{res: proto.JobResult{Files: &proto.FilesResult{Content: []byte("K=1")}}}
	_, err := Read(context.Background(), jobs, target(false), tenancy.RoleDeveloper, ".env")
	var fe *ForbiddenError
	if !errors.As(err, &fe) {
		t.Fatalf("developer reading .env: err = %v, want ForbiddenError", err)
	}
	if got, err := Read(context.Background(), jobs, target(false), tenancy.RoleAdmin, ".env"); err != nil || string(got) != "K=1" {
		t.Errorf("admin reading .env = %q, %v", got, err)
	}
}

func TestReadOnlyVolumeTakesNoChange(t *testing.T) {
	tg := target(true)
	if err := tg.Check(tenancy.RoleOwner, files.OpWrite, "a.txt"); err == nil {
		t.Error("write to a read-only volume was allowed")
	}
	if err := tg.Check(tenancy.RoleOwner, files.OpRead, "a.txt"); err != nil {
		t.Errorf("read of a read-only volume refused: %v", err)
	}
}

func TestHelperRefusalComesBackAsInvalid(t *testing.T) {
	jobs := &fakeJobs{res: proto.JobResult{OK: false, Message: "a.txt is not a folder"}}
	_, err := Run(context.Background(), jobs, target(false), proto.FilesJob{Op: proto.FilesMkdir, Path: "a.txt"})
	var ie *actions.InvalidError
	if !errors.As(err, &ie) || ie.Message != "a.txt is not a folder" {
		t.Errorf("err = %v, want the helper's words as invalid input", err)
	}
}

func TestOfflineServerSaysSo(t *testing.T) {
	jobs := &fakeJobs{offline: true}
	_, err := Run(context.Background(), jobs, target(false), proto.FilesJob{Op: proto.FilesList})
	if !errors.Is(err, ErrOffline) {
		t.Errorf("err = %v, want ErrOffline", err)
	}
}

func TestSummaryNamesVolumeAndPathOnly(t *testing.T) {
	got := summary(files.OpWrite, "site/index.html", nil, "data", "Shop")
	want := "Changed text file site/index.html in volume data of Shop"
	if got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
}
