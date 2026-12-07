package agent

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// stopFake lists SFTP containers and records which were stopped.
type stopFake struct {
	Driver
	have    []docker.SFTPContainer
	stopped []string
}

func (s *stopFake) SFTPContainers(context.Context) ([]docker.SFTPContainer, error) {
	return s.have, nil
}
func (s *stopFake) StopSFTP(_ context.Context, name string) error {
	s.stopped = append(s.stopped, name)
	return nil
}
func (s *stopFake) RemoveSFTP(context.Context, string) error          { return nil }
func (s *stopFake) StartSFTP(context.Context, docker.SFTPSpec) error  { return nil }
func (s *stopFake) VolumeDir(context.Context, string) (string, error) { return "", nil }
func (s *stopFake) HasImage(context.Context, string) bool             { return true }

// #1493: an SFTP access that ended (turned off, its admin removed, or its
// time up) stops at once, before the heal; one still on keeps running.
func TestEndedSFTPStopsBeforeTheHeal(t *testing.T) {
	f := &stopFake{have: []docker.SFTPContainer{
		{Name: "stackstead-sftp-on", AccessID: "on", Running: true},
		{Name: "stackstead-sftp-off", AccessID: "off", Running: true},
		{Name: "stackstead-sftp-late", AccessID: "late", Running: true},
		{Name: "stackstead-sftp-down", AccessID: "down", Running: false},
	}}
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	r := &Reconciler{Driver: f, Now: func() time.Time { return now }}
	r.stopEndedSFTP(context.Background(), proto.Desired{SFTP: []proto.SFTPAccess{
		{ID: "on", Until: now.Add(time.Hour).Unix()},
		{ID: "late", Until: now.Add(-time.Minute).Unix()},
	}})
	if len(f.stopped) != 2 || f.stopped[0] != "stackstead-sftp-off" || f.stopped[1] != "stackstead-sftp-late" {
		t.Fatalf("stopped %v, want off and late", f.stopped)
	}
}
