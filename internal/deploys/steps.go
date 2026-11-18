// A deployment's steps, for the pipeline screen: when each began waiting,
// when it ran, how it ended, and its log. Logs are kept with the deployment,
// with the service's secrets hidden before anything is stored, and a very
// long log keeps its start and its end. Followers of a step get its new
// lines as they are kept.
package deploys

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// StepState is where a step is.
type StepState string

// The states a step goes through. A step begins waiting (for a build slot,
// say), runs, and ends in one of the last four.
const (
	StepWaiting   StepState = "waiting"
	StepRunning   StepState = "running"
	StepSucceeded StepState = "succeeded"
	StepFailed    StepState = "failed"
	StepSkipped   StepState = "skipped"
	StepCancelled StepState = "cancelled"
)

// Ended reports whether a step in this state is over.
func (s StepState) Ended() bool { return s != StepWaiting && s != StepRunning }

// Step is one step of a deployment. StartedAt is when it began waiting,
// RunAt when it started running (nil while it waits, and for a step that
// never ran).
type Step struct {
	Key        string     `json:"key"`
	State      StepState  `json:"state"`
	StartedAt  time.Time  `json:"startedAt"`
	RunAt      *time.Time `json:"runAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	Message    string     `json:"message,omitempty"`
}

const (
	// logHalf is how much of a long log's start, and of its end, is kept:
	// a step keeps at most 1 MiB.
	logHalf = 512 << 10
	logMax  = 2 * logHalf
	// maskerAge is how long a step's secret masker is reused: lines come
	// every half second while a build runs.
	maskerAge = 10 * time.Second
)

// StepEvent is what a follower of a step's log receives: new lines (Offset
// is how many bytes the log held before them), or the step's end.
type StepEvent struct {
	Lines  []string
	Offset int64
	Done   bool
	State  StepState
}

type stepID struct {
	dep uuid.UUID
	key string
}

type cachedMasker struct {
	mask func(string) string
	at   time.Time
}

// Steps keeps deployments' steps.
type Steps struct {
	pool *pgxpool.Pool
	box  *secrets.Box

	mu        sync.Mutex
	followers map[stepID]map[chan StepEvent]struct{}
	maskers   map[stepID]cachedMasker
}

// NewSteps returns Steps over pool; box opens the secrets that logs hide.
func NewSteps(pool *pgxpool.Pool, box *secrets.Box) *Steps {
	return &Steps{pool: pool, box: box, followers: map[stepID]map[chan StepEvent]struct{}{}, maskers: map[stepID]cachedMasker{}}
}

// Begin records that a step began: it waits until Running. Beginning a step
// again (a retry) starts it afresh, with an empty log.
func (s *Steps) Begin(ctx context.Context, dep uuid.UUID, key string) error {
	_, err := s.pool.Exec(ctx, `insert into deployment_steps (deployment_id, key) values ($1, $2)
		on conflict (deployment_id, key) do update set state = 'waiting', started_at = now(), run_at = null,
			finished_at = null, message = null, log = '', log_tail = '', log_cut = 0`, dep, key)
	return err
}

// Running records that a step started running. Saying so again changes
// nothing, and so does saying it of a step that already ended.
func (s *Steps) Running(ctx context.Context, dep uuid.UUID, key string) error {
	tag, err := s.pool.Exec(ctx, `update deployment_steps set
			run_at = case when state = 'waiting' then now() else run_at end,
			state = case when state = 'waiting' then 'running' else state end
		where deployment_id = $1 and key = $2`, dep, key)
	if err == nil && tag.RowsAffected() == 0 {
		err = projects.ErrNotFound
	}
	return err
}

// Finish records how a step ended, with a message for a failure, and tells
// its followers.
func (s *Steps) Finish(ctx context.Context, dep uuid.UUID, key string, state StepState, message string) error {
	if !state.Ended() {
		return fmt.Errorf("finish a step as %s", state)
	}
	tag, err := s.pool.Exec(ctx, `update deployment_steps set state = $3, message = nullif($4, ''), finished_at = now()
		where deployment_id = $1 and key = $2`, dep, key, string(state), message)
	if err == nil && tag.RowsAffected() == 0 {
		err = projects.ErrNotFound
	}
	if err == nil {
		s.publish(stepID{dep, key}, StepEvent{Done: true, State: state})
		s.mu.Lock()
		delete(s.maskers, stepID{dep, key})
		s.mu.Unlock()
	}
	return err
}

// Append adds lines to a step's log. The secrets of the deployment's
// services are hidden first; when they cannot be read, the lines are left
// out and the log says so (never shown unchecked). Past 1 MiB the log keeps
// its first and its last half megabyte, cut between lines.
func (s *Steps) Append(ctx context.Context, dep uuid.UUID, key string, lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	text := strings.Join(lines, "\n") + "\n"
	if mask, err := s.masker(ctx, dep, key); err != nil {
		text = "(" + strconv.Itoa(len(lines)) + " lines are not shown: they could not be checked for secrets.)\n"
	} else {
		text = mask(text)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var head, tail string
	var cut int64
	err = tx.QueryRow(ctx, `select log, log_tail, log_cut from deployment_steps where deployment_id = $1 and key = $2 for update`, dep, key).Scan(&head, &tail, &cut)
	if errors.Is(err, pgx.ErrNoRows) {
		return projects.ErrNotFound
	}
	if err != nil {
		return err
	}
	written := int64(len(head)+len(tail)) + cut
	head, tail, cut = capStepLog(head, tail, cut, text)
	if _, err := tx.Exec(ctx, `update deployment_steps set log = $3, log_tail = $4, log_cut = $5 where deployment_id = $1 and key = $2`,
		dep, key, head, tail, cut); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.publish(stepID{dep, key}, StepEvent{Lines: strings.Split(strings.TrimSuffix(text, "\n"), "\n"), Offset: written})
	return nil
}

// capStepLog adds text to a log kept as head, tail and the bytes cut between
// them, so it stays within logMax.
func capStepLog(head, tail string, cut int64, text string) (string, string, int64) {
	if cut == 0 && tail == "" {
		if len(head)+len(text) <= logMax {
			return head + text, "", 0
		}
		// The first time over: the start stays as it is from now on.
		all := head + text
		end := strings.LastIndexByte(all[:logHalf], '\n') + 1
		head, tail = all[:end], all[end:]
	} else {
		tail += text
	}
	if over := len(tail) - logHalf; over > 0 {
		next := strings.IndexByte(tail[over:], '\n')
		drop := len(tail)
		if next >= 0 {
			drop = over + next + 1
		}
		cut += int64(drop)
		tail = tail[drop:]
	}
	return head, tail, cut
}

// Log returns a step's whole log as it is kept.
func (s *Steps) Log(ctx context.Context, dep uuid.UUID, key string) (string, error) {
	text, _, err := s.LogAt(ctx, dep, key)
	return text, err
}

// StepLog returns a step's whole log as it is kept, read with q.
func StepLog(ctx context.Context, q db.Querier, dep uuid.UUID, key string) (string, error) {
	text, _, err := logAt(ctx, q, dep, key)
	return text, err
}

// LogAt is Log, and how many bytes the log has held: a follower skips
// events with a smaller Offset, which the log already shows.
func (s *Steps) LogAt(ctx context.Context, dep uuid.UUID, key string) (string, int64, error) {
	return logAt(ctx, s.pool, dep, key)
}

func logAt(ctx context.Context, q db.Querier, dep uuid.UUID, key string) (string, int64, error) {
	var head, tail string
	var cut int64
	err := q.QueryRow(ctx, `select log, log_tail, log_cut from deployment_steps where deployment_id = $1 and key = $2`, dep, key).Scan(&head, &tail, &cut)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, projects.ErrNotFound
	}
	if err != nil {
		return "", 0, err
	}
	written := int64(len(head)+len(tail)) + cut
	if cut == 0 {
		return head + tail, written, nil
	}
	return head + "… " + sizeText(cut) + " of lines were cut here, to keep the log under 1 MB …\n" + tail, written, nil
}

// sizeText writes a number of bytes for a person: 2.1 MB, 640 KB.
func sizeText(n int64) string {
	if n >= 1<<20 {
		return strconv.FormatFloat(float64(n*10/(1<<20))/10, 'f', -1, 64) + " MB"
	}
	return strconv.FormatInt(max(n/1024, 1), 10) + " KB"
}

// List returns a deployment's steps in the order they began.
func (s *Steps) List(ctx context.Context, dep uuid.UUID) ([]Step, error) {
	return StepsOf(ctx, s.pool, dep)
}

// StepsOf lists a deployment's steps with q (a transaction, say).
func StepsOf(ctx context.Context, q db.Querier, dep uuid.UUID) ([]Step, error) {
	rows, err := q.Query(ctx, `select key, state, started_at, run_at, finished_at, coalesce(message, '')
		from deployment_steps where deployment_id = $1 order by started_at, key`, dep)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Step, error) {
		var st Step
		var state string
		err := r.Scan(&st.Key, &state, &st.StartedAt, &st.RunAt, &st.FinishedAt, &st.Message)
		st.State = StepState(state)
		return st, err
	})
}

// State returns one step's state.
func (s *Steps) State(ctx context.Context, dep uuid.UUID, key string) (StepState, error) {
	var state string
	err := s.pool.QueryRow(ctx, `select state from deployment_steps where deployment_id = $1 and key = $2`, dep, key).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", projects.ErrNotFound
	}
	return StepState(state), err
}

// Follow returns new lines and the end of a step as they happen. A follower
// that falls behind has its channel closed; it can start over from the
// stored log. Call stop when done.
func (s *Steps) Follow(dep uuid.UUID, key string) (events <-chan StepEvent, stop func()) {
	ch := make(chan StepEvent, 256)
	id := stepID{dep, key}
	s.mu.Lock()
	if s.followers[id] == nil {
		s.followers[id] = map[chan StepEvent]struct{}{}
	}
	s.followers[id][ch] = struct{}{}
	s.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if _, ok := s.followers[id][ch]; ok {
				delete(s.followers[id], ch)
				close(ch)
			}
			if len(s.followers[id]) == 0 {
				delete(s.followers, id)
			}
		})
	}
}

func (s *Steps) publish(id stepID, ev StepEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.followers[id] {
		select {
		case ch <- ev:
		default: // behind: let it start over rather than miss lines
			delete(s.followers[id], ch)
			close(ch)
		}
	}
}

// masker hides the secrets of the services a step belongs to: the one in
// its key (build:<id>, start:<id>), or every service of the deployment.
func (s *Steps) masker(ctx context.Context, dep uuid.UUID, key string) (func(string) string, error) {
	id := stepID{dep, key}
	s.mu.Lock()
	m, ok := s.maskers[id]
	s.mu.Unlock()
	if ok && time.Since(m.at) < maskerAge {
		return m.mask, nil
	}
	var ws uuid.UUID
	var svcs []uuid.UUID
	var one *uuid.UUID
	if err := s.pool.QueryRow(ctx, `select workspace_id, service_id, service_ids from deployments where id = $1`, dep).Scan(&ws, &one, &svcs); err != nil {
		return nil, err
	}
	if _, rest, found := strings.Cut(key, ":"); found {
		if sid, err := uuid.Parse(rest); err == nil {
			svcs = []uuid.UUID{sid}
		}
	} else if len(svcs) == 0 && one != nil {
		svcs = []uuid.UUID{*one}
	}
	var masks []func(string) string
	for _, sid := range svcs {
		mask, err := variables.MaskerFor(ctx, s.pool, s.box, ws, sid, variables.Live)
		if errors.Is(err, projects.ErrNotFound) {
			continue // the service was removed; it has no secrets left to hide
		}
		if err != nil {
			return nil, err
		}
		masks = append(masks, mask)
	}
	mask := func(text string) string {
		for _, m := range masks {
			text = m(text)
		}
		return text
	}
	s.mu.Lock()
	s.maskers[id] = cachedMasker{mask: mask, at: time.Now()}
	s.mu.Unlock()
	return mask, nil
}
