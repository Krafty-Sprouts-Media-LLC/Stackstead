// Package logs searches a service's kept output on its server's helper, for
// the dashboard and for AI clients, cleaning every line before it leaves
// (Phase 5 log search; shared with the Phase 7 investigation tools). Phase 8
// rest adds SearchParts: every part of an app, in parallel per server.
package logs

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/loglevel"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Jobs runs a job on a server's helper (deploys.Engine).
type Jobs interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// JobTimeout bounds one search.
const JobTimeout = 20 * time.Second

// ErrOffline is a server that is not connected, so its output cannot be
// searched now.
var ErrOffline = errors.New("the server running this app is not connected, so its kept output cannot be searched right now")

// JobError is a search the helper refused or could not run, in its words.
type JobError struct{ Message string }

func (e *JobError) Error() string { return e.Message }

// Search runs a log job (JobLogSearch or JobLogAround) on server and cleans
// every line with clean.
func Search(ctx context.Context, jobs Jobs, server uuid.UUID, kind proto.JobKind, q proto.LogQuery, clean func(string) string) (proto.LogPage, error) {
	ctx, cancel := context.WithTimeout(ctx, JobTimeout)
	defer cancel()
	res, err := jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: kind, Timeout: JobTimeout, Logs: &q}, nil)
	if err != nil {
		return proto.LogPage{}, ErrOffline
	}
	if !res.OK || res.Logs == nil {
		return proto.LogPage{}, &JobError{Message: res.Message}
	}
	// Clean into new lines: the result's own may be shared with its sender.
	page := *res.Logs
	page.Lines = make([]proto.LogLine, len(res.Logs.Lines))
	for i, l := range res.Logs.Lines {
		if l.Level == "" { // a helper that predates levels: read it before masking
			l.Level = loglevel.Classify(l.Text)
		}
		l.Text = clean(l.Text)
		page.Lines[i] = l
	}
	return page, nil
}

// PartOn is one service to search, on the server that keeps its output.
type PartOn struct {
	ServiceID uuid.UUID
	ServerID  uuid.UUID
}

// MissingServer is a server that did not answer a multi-part search.
type MissingServer struct {
	ServerID uuid.UUID `json:"serverId"`
	Name     string    `json:"name"`
}

// Merged is every part's search result, lines newest first.
type Merged struct {
	Lines   []proto.LogLine
	Buckets []proto.LogBucket
	Counts  []proto.LogCountByPart
	Missing []MissingServer
	Next    string
	Partial bool
}

// SearchParts searches every part in parallel (one goroutine per server),
// merges lines by time newest first, sums buckets, and names servers that
// did not answer. clean runs on every line before it is kept.
func SearchParts(ctx context.Context, jobs Jobs, parts []PartOn, q proto.LogQuery, clean func(string) string) (Merged, error) {
	if clean == nil {
		clean = func(s string) string { return s }
	}
	if len(parts) == 0 {
		return Merged{}, nil
	}
	cursors := decodePartCursors(q.Cursor)
	byServer := map[uuid.UUID][]PartOn{}
	order := []uuid.UUID{}
	for _, p := range parts {
		if _, ok := byServer[p.ServerID]; !ok {
			order = append(order, p.ServerID)
		}
		byServer[p.ServerID] = append(byServer[p.ServerID], p)
	}

	type serverOut struct {
		server  uuid.UUID
		pages   []proto.LogPage
		offline bool
	}
	outs := make([]serverOut, len(order))
	var wg sync.WaitGroup
	for i, sid := range order {
		wg.Add(1)
		go func(i int, sid uuid.UUID, group []PartOn) {
			defer wg.Done()
			o := serverOut{server: sid}
			for _, p := range group {
				pq := q
				pq.ServiceID = p.ServiceID.String()
				pq.Cursor = cursors[p.ServiceID.String()]
				page, err := Search(ctx, jobs, sid, proto.JobLogSearch, pq, clean)
				if err != nil {
					o.offline = true
					o.pages = nil
					break
				}
				o.pages = append(o.pages, page)
			}
			outs[i] = o
		}(i, sid, byServer[sid])
	}
	wg.Wait()

	var (
		merged  Merged
		nextMap = map[string]string{}
		buckets []proto.LogBucket
	)
	limit := q.Limit
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	for _, o := range outs {
		if o.offline {
			merged.Missing = append(merged.Missing, MissingServer{ServerID: o.server})
			continue
		}
		for _, page := range o.pages {
			merged.Lines = append(merged.Lines, page.Lines...)
			merged.Counts = append(merged.Counts, page.Counts...)
			if page.Partial {
				merged.Partial = true
			}
			if page.Next != "" && len(page.Lines) > 0 {
				svc := page.Lines[0].ServiceID
				if svc == "" && len(page.Counts) > 0 {
					svc = page.Counts[0].ServiceID
				}
				if svc != "" {
					nextMap[svc] = page.Next
				}
			}
			if len(page.Buckets) > 0 {
				if buckets == nil {
					buckets = make([]proto.LogBucket, len(page.Buckets))
					copy(buckets, page.Buckets)
					for i := range buckets {
						buckets[i].Matches, buckets[i].Errors = 0, 0
					}
				}
				for i := range page.Buckets {
					if i >= len(buckets) {
						break
					}
					buckets[i].Matches += page.Buckets[i].Matches
					buckets[i].Errors += page.Buckets[i].Errors
					if buckets[i].At.IsZero() {
						buckets[i].At = page.Buckets[i].At
					}
				}
			}
		}
	}
	merged.Buckets = buckets
	sort.SliceStable(merged.Lines, func(i, j int) bool {
		return merged.Lines[i].At.After(merged.Lines[j].At)
	})
	if len(merged.Lines) > limit {
		// Truncation: keep cursors so the next page can continue per part.
		for _, l := range merged.Lines[limit:] {
			if l.ServiceID != "" && l.Cursor != "" {
				if _, ok := nextMap[l.ServiceID]; !ok {
					nextMap[l.ServiceID] = l.Cursor
				}
			}
		}
		merged.Lines = merged.Lines[:limit]
	}
	merged.Next = encodePartCursors(nextMap)
	return merged, nil
}

func encodePartCursors(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	b, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return string(b)
}

func decodePartCursors(s string) map[string]string {
	if s == "" {
		return map[string]string{}
	}
	var m map[string]string
	if json.Unmarshal([]byte(s), &m) != nil || m == nil {
		// A single-part cursor from before multi-part (plain day.n).
		return map[string]string{}
	}
	return m
}
