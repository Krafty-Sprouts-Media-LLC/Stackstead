package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	cerrdefs "github.com/containerd/errdefs"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// volumeDirDriver answers VolumeDir only; nothing else may be reached.
type volumeDirDriver struct {
	mysqlImportDriver
	err error
}

func (v volumeDirDriver) VolumeDir(context.Context, string) (string, error) { return "", v.err }

// Only a volume that is not there is empty (review of #1485, blocker 5a): any
// other error fails, so an import holds instead of starting a site's
// database empty while its data sits in the old volume.
func TestImportVolumeEmptyOnlyWhenNotThere(t *testing.T) {
	r := &Reconciler{}
	gone := fmt.Errorf("inspect: %w", cerrdefs.ErrNotFound)
	out := &proto.MySQLImportResult{}
	if msg := r.importVolume(context.Background(), volumeDirDriver{err: gone}, &proto.MySQLImportJob{Volume: "shop_db"}, out); msg != "" || !out.Empty {
		t.Fatalf("a volume not there: %q empty %v", msg, out.Empty)
	}
	out = &proto.MySQLImportResult{}
	msg := r.importVolume(context.Background(), volumeDirDriver{err: errors.New("Cannot connect to the Docker daemon")}, &proto.MySQLImportJob{Volume: "shop_db"}, out)
	if out.Empty || !strings.Contains(msg, "Could not read the volume shop_db") {
		t.Fatalf("another error: %q empty %v", msg, out.Empty)
	}
}
