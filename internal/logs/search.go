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
	// Partial says a part's search stopped at its time limit: nothing before
	// ReadUntil was searched in every part.
	Partial   bool
	ReadUntil time.Time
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
		if cursors[p.ServiceID.String()] == partDone {
			continue // every line of it was given on an earlier page
		}
		if _, ok := byServer[p.ServerID]; !ok {
			order = append(order, p.ServerID)
		}
		byServer[p.ServerID] = append(byServer[p.ServerID], p)
	}

	type partPage struct {
		proto.LogPage
		part string
	}
	type serverOut struct {
		server  uuid.UUID
		pages   []partPage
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
				o.pages = append(o.pages, partPage{page, p.ServiceID.String()})
			}
			outs[i] = o
		}(i, sid, byServer[sid])
	}
	wg.Wait()

	var (
		merged Merged
		// Where each part goes on on the next page (#2303): below its oldest
		// line on this one; its page's own end when all of that page is on
		// this one; where it was when none is.
		nextMap = map[string]string{}
		given   = map[string]int{} // each part's lines found
		ends    = map[string]string{}
		buckets []proto.LogBucket
	)
	for part, at := range cursors {
		nextMap[part] = at
	}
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
			for i := range page.Lines {
				page.Lines[i].ServiceID = page.part
			}
			merged.Lines = append(merged.Lines, page.Lines...)
			merged.Counts = append(merged.Counts, page.Counts...)
			if page.Partial {
				merged.Partial = true
				if page.ReadUntil.After(merged.ReadUntil) {
					merged.ReadUntil = page.ReadUntil
				}
			}
			given[page.part], ends[page.part] = len(page.Lines), page.Next
			if page.Next == "" {
				ends[page.part] = partDone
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
		merged.Lines = merged.Lines[:limit]
	}
	kept, oldest := map[string]int{}, map[string]string{}
	for _, l := range merged.Lines {
		kept[l.ServiceID]++
		oldest[l.ServiceID] = l.Cursor
	}
	for part, end := range ends {
		switch {
		case kept[part] == given[part]:
			nextMap[part] = end
		case kept[part] > 0:
			nextMap[part] = oldest[part]
		default:
			nextMap[part] = cursors[part] // none of its lines fitted: asked again
		}
	}
	for _, at := range nextMap {
		if at != partDone {
			merged.Next = encodePartCursors(nextMap)
			break
		}
	}
	return merged, nil
}

// partDone is the cursor of a part with no older line.
const partDone = "end"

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
