package agent

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

// joinedDump is the dump of one database, read whole from a bundle.
func joinedDump(bundle []byte, name string) ([]byte, error) {
	var out bytes.Buffer
	err := readPGBundle(bytes.NewReader(bundle), func(n string, r io.Reader) error {
		if n == name {
			_, err := io.Copy(&out, r)
			return err
		}
		return nil
	})
	return out.Bytes(), err
}

// Each database's dump comes back whole and in order, across parts, with
// an empty one too.
func TestPGBundleKeepsEachDumpWhole(t *testing.T) {
	defer func(n int) { pgBundlePart = n }(pgBundlePart)
	pgBundlePart = 7
	dumps := map[string]string{"My-App.db": "PGDMP-the-main-database-dump", "shop": "PGDMP-shop", "empty": ""}
	var out bytes.Buffer
	err := writePGBundle(context.Background(), []string{"My-App.db", "shop", "empty"}, func(_ context.Context, name string, w io.Writer) error {
		_, err := io.WriteString(w, dumps[name])
		return err
	}, &out)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	if err := readPGBundle(bytes.NewReader(out.Bytes()), func(name string, r io.Reader) error {
		order = append(order, name)
		b, err := io.ReadAll(r)
		if string(b) != dumps[name] {
			t.Fatalf("%s = %q, want %q", name, b, dumps[name])
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(order, []string{"My-App.db", "shop", "empty"}) {
		t.Fatalf("order = %v", order)
	}
	if !strings.Contains(out.String(), "cat <database>/*.part") {
		t.Fatal("the file does not say how to get a database back by hand")
	}
}

// A dump that fails fails the whole file.
func TestPGBundleFailsWithADump(t *testing.T) {
	err := writePGBundle(context.Background(), []string{"app", "shop"}, func(_ context.Context, name string, w io.Writer) error {
		if name == "shop" {
			_, _ = io.WriteString(w, "PGDMP-half")
			return errors.New("connection lost")
		}
		_, err := io.WriteString(w, "PGDMP-app")
		return err
	}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "shop") || !strings.Contains(err.Error(), "connection lost") {
		t.Fatalf("err = %v", err)
	}
}

// A reader may stop early: the rest of its database is skipped, and the
// next database still comes whole.
func TestPGBundleReaderMayStopEarly(t *testing.T) {
	defer func(n int) { pgBundlePart = n }(pgBundlePart)
	pgBundlePart = 4
	var out bytes.Buffer
	if err := writePGBundle(context.Background(), []string{"app", "shop"}, func(_ context.Context, name string, w io.Writer) error {
		_, err := io.WriteString(w, strings.Repeat(name, 10))
		return err
	}, &out); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	if err := readPGBundle(bytes.NewReader(out.Bytes()), func(name string, r io.Reader) error {
		b := make([]byte, 3)
		if name == "app" {
			_, err := io.ReadFull(r, b)
			got[name] = string(b)
			return err
		}
		all, err := io.ReadAll(r)
		got[name] = string(all)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got["app"] != "app" || got["shop"] != strings.Repeat("shop", 10) {
		t.Fatalf("got %v", got)
	}
	if b, _ := joinedDump(out.Bytes(), "app"); string(b) != strings.Repeat("app", 10) {
		t.Fatalf("app = %q", b)
	}
}

// A name the helper would not write into a command is refused.
func TestPGBundleRefusesStrangeNames(t *testing.T) {
	if err := writePGBundle(context.Background(), []string{`x";drop`}, func(_ context.Context, _ string, w io.Writer) error {
		_, err := fmt.Fprint(w, "PGDMP")
		return err
	}, io.Discard); err == nil {
		t.Fatal("a strange name was written")
	}
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	_ = tw.WriteHeader(&tar.Header{Name: `x";drop/000000.part`, Mode: 0o600, Size: 1})
	_, _ = tw.Write([]byte("x"))
	_ = tw.Close()
	if err := readPGBundle(bytes.NewReader(b.Bytes()), func(string, io.Reader) error { return nil }); err == nil {
		t.Fatal("a strange name was read")
	}
}
