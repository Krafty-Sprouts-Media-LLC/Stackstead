// Tests for the brain-helper message envelope.
package proto_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func roundTrip[T any](t *testing.T, typ string, in T) {
	t.Helper()
	b, err := proto.Encode(typ, in)
	if err != nil {
		t.Fatal(err)
	}
	env, err := proto.Decode(b)
	if err != nil || env.V != proto.Version || env.Type != typ {
		t.Fatalf("decode envelope = %+v, %v", env, err)
	}
	var out T
	if err := json.Unmarshal(env.Body, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("%s round trip:\n in  %+v\n out %+v", typ, in, out)
	}
}

func TestEncodeDecode_RoundTrip(t *testing.T) {
	at := time.Date(2026, 11, 5, 10, 0, 15, 0, time.UTC)
	roundTrip(t, proto.TypeHello, proto.Hello{AgentVersion: "0.1.0", Hostname: "edge-01", OS: "linux", OSVersion: "Ubuntu 24.04", Arch: "amd64", CPUCount: 4, MemTotalBytes: 8 << 30, DiskTotalBytes: 160 << 30})
	roundTrip(t, proto.TypeWelcome, proto.Welcome{ServerID: "0193", MetricsIntervalSec: 15, MetricsIntervalMs: 100})
	roundTrip(t, proto.TypeMetrics, proto.Metrics{At: at, CPUPct: 42.5, MemUsedBytes: 1 << 30, DiskUsedBytes: 129 << 30, Load1: 1.6, Load5: 1.4, Load15: 1.5, NetRxBps: 1000, NetTxBps: 8000})
	roundTrip(t, proto.TypeBye, proto.Bye{Reason: "server removed"})
	roundTrip(t, proto.TypeJoin, proto.JoinRequest{Code: "ABCD-EFGH", CSRPEM: "-----BEGIN", Hello: proto.Hello{Hostname: "h"}})
	roundTrip(t, proto.TypeJoined, proto.JoinResponse{ServerID: "s", CertPEM: "c", CAPEM: "a", ConnectURL: "wss://control.example.com:7443/connect"})
}

func TestDecode_RejectsOtherVersion(t *testing.T) {
	if _, err := proto.Decode([]byte(`{"v":2,"type":"hello","body":{}}`)); !errors.Is(err, proto.ErrUnsupportedVersion) {
		t.Fatalf("err = %v, want ErrUnsupportedVersion", err)
	}
}

func TestDecode_UnknownTypeIsNotAnError(t *testing.T) {
	env, err := proto.Decode([]byte(`{"v":1,"type":"from-the-future","body":{"x":1}}`))
	if err != nil || env.Type != "from-the-future" {
		t.Fatalf("Decode = %+v, %v", env, err)
	}
}

func TestDecode_GarbageIsAnError(t *testing.T) {
	if _, err := proto.Decode([]byte(`not json`)); err == nil {
		t.Fatal("want error")
	}
}

func TestWelcome_Interval(t *testing.T) {
	if d := (proto.Welcome{MetricsIntervalSec: 15}).Interval(); d != 15*time.Second {
		t.Fatalf("sec interval = %v", d)
	}
	if d := (proto.Welcome{MetricsIntervalSec: 15, MetricsIntervalMs: 100}).Interval(); d != 100*time.Millisecond {
		t.Fatalf("ms interval = %v", d)
	}
	if d := (proto.Welcome{}).Interval(); d != 15*time.Second {
		t.Fatalf("default interval = %v", d)
	}
}
