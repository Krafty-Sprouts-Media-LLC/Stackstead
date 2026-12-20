// The stored bookings, refreshed hourly from each part's busiest hour of
// the last week, and the SQL that sums what a server's parts book (#1619).
package booking

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ForNew is what one copy of a part books: Book with the part's kind, and
// for a preview (decision 0014) a ceiling of at most proto.PreviewMemoryBytes
// and no kind, so it books half its preview ceiling until it has a day of
// its own history (spec call 2).
func ForNew(ceiling int64, preview bool, image, engine string, h *History) int64 {
	b, _ := forPart(ceiling, preview, image, engine, h)
	return b
}

func forPart(ceiling int64, preview bool, image, engine string, h *History) (int64, string) {
	estimate := Estimate(image, engine)
	if preview {
		if ceiling <= 0 || ceiling > proto.PreviewMemoryBytes {
			ceiling = proto.PreviewMemoryBytes
		}
		estimate = 0
	}
	return Book(ceiling, h, estimate)
}

// Booked is what one copy of a part books now, why, and the busiest
// moment it came from when measured: Part's rule, from the stored peak and
// the ceiling as it is now. For the part's own page.
type Booked struct {
	Bytes     int64  `json:"bookedBytes"`
	Why       string `json:"bookedWhy"`
	PeakBytes *int64 `json:"bookedPeakBytes,omitempty"`
}

// Of is what the part id books now.
func Of(ctx context.Context, q db.Querier, id uuid.UUID) (Booked, error) {
	var ceiling, learned int64
	var preview, full bool
	var image, engine, why string
	var peak *int64
	if err := q.QueryRow(ctx, `select `+Ceiling("s", "e")+`, e.pull_request is not null, s.image, coalesce(s.settings -> 'database' ->> 'engine', ''),
			coalesce(s.booked_why, ''), s.booked_peak_bytes, `+learnedSQL("s")+`, s.book_full
		from services s join environments e on e.id = s.environment_id and e.workspace_id = s.workspace_id where s.id = $1`, id).Scan(&ceiling, &preview, &image, &engine, &why, &peak, &learned, &full); err != nil {
		return Booked{}, err
	}
	if full && ceiling > 0 {
		// Kept at its whole limit, whatever it uses (#2034).
		return Booked{Bytes: ceiling, Why: "full", PeakBytes: peak}, nil
	}
	if !preview && (why != "measured" || peak == nil) && learned > 0 {
		// Learning, and the owner's own parts of its kind say what it needs (#2034).
		if ceiling > 0 {
			learned = min(learned, ceiling)
		}
		return Booked{Bytes: learned, Why: "yours"}, nil
	}
	var h *History
	if why == "measured" && peak != nil {
		h = &History{PeakBytes: *peak, Span: Learning}
	}
	b := Booked{}
	b.Bytes, b.Why = forPart(ceiling, preview, image, engine, h)
	if h != nil {
		b.PeakBytes = peak
	}
	return b, nil
}

// Ceiling is the SQL for the memory ceiling of the part s in environment e:
// as it runs, or as it will once deployed (spec call 1), 0 for none; a
// preview's is capped as ForNew caps it.
func Ceiling(s, e string) string {
	c := fmt.Sprintf(`coalesce(nullif((coalesce(%[1]s.live_settings, %[1]s.settings) ->> 'memoryBytes')::bigint, 0), 0)`, s)
	return fmt.Sprintf(`(case when %[2]s.pull_request is not null then least(coalesce(nullif(%[1]s, 0), %[3]d), %[3]d) else %[1]s end)`, c, e, proto.PreviewMemoryBytes)
}

// estimateSQL is Estimate in SQL, made from the same tables, 0 for a preview.
func estimateSQL(s, e string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `(case when %s.pull_request is not null then 0`, e)
	for _, k := range sortedKeys(byEngine) {
		fmt.Fprintf(&b, ` when %s.settings -> 'database' ->> 'engine' = '%s' then %d`, s, k, byEngine[k])
	}
	// Repository: the last path element, without a digest or a tag.
	repo := fmt.Sprintf(`lower(split_part(regexp_replace(split_part(%s.image, '@', 1), '^.*/', ''), ':', 1))`, s)
	for _, k := range sortedKeys(byImage) {
		fmt.Fprintf(&b, ` when %s = '%s' then %d`, repo, k, byImage[k])
	}
	b.WriteString(` else 0 end)`)
	return b.String()
}

func sortedKeys(m map[string]int64) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Part is the SQL for what one copy of the part s (in environment e) books:
// Book, worked out from its stored busiest peak and its ceiling as it is
// now, so a ceiling changed since the last refresh counts at once; a part
// without a day of history books its starting estimate.
func Part(s, e string) string {
	c := Ceiling(s, e)
	capped := func(x string) string {
		return fmt.Sprintf(`(case when %[1]s > 0 then least(%[2]s, %[1]s) else %[2]s end)`, c, x)
	}
	measured := capped(fmt.Sprintf(`greatest((((%[1]s.booked_peak_bytes * 5 + 3) / 4 + %[2]d) / %[3]d) * %[3]d, %[3]d)`, s, MinBytes-1, MinBytes))
	est := estimateSQL(s, e)
	// Before a day of its own history: what the owner's own parts of its
	// kind book (#2034), else the figure measured for its kind, else half
	// its ceiling. A preview's part learns from nobody (decision 0014).
	learned := fmt.Sprintf(`(case when %s.pull_request is not null then 0 else %s end)`, e, learnedSQL(s))
	// Up at once (#2034): a part using more right now than it books counts
	// what it uses now and a quarter more, before the hourly refresh sees it,
	// so a new app is never placed on top of a part that just got busy. Down
	// only with the refresh, from the week's peak.
	now := capped(fmt.Sprintf(`((((coalesce((select max(cs.mem_bytes) from container_samples cs
		where cs.service_id = %[1]s.id and cs.at >= now() - interval '%[2]d seconds'), 0) * 5 + 3) / 4 + %[3]d) / %[4]d) * %[4]d)`,
		s, int(LiveWindow.Seconds()), MinBytes-1, MinBytes))
	base := fmt.Sprintf(`(case when %[1]s.booked_why = 'measured' and %[1]s.booked_peak_bytes is not null then %[2]s
		when %[8]s > 0 then %[9]s
		when %[3]s > 0 then %[4]s
		when %[5]s > 0 then %[6]s
		else %[7]d end)`, s, measured, est, capped(est), c, capped(fmt.Sprintf(`greatest(%s / 2, %d)`, c, NewMinBytes)), NoCeilingBytes, learned, capped(learned))
	return fmt.Sprintf(`(case when %[1]s.book_full and %[2]s > 0 then %[2]s else greatest(%[3]s, %[4]s) end)::bigint`, s, c, base, now)
}

// NewPreview is the SQL for what a preview copy of the part s books when
// it is made: ForNew for a preview with no history, so half its preview
// ceiling (decision 0014), at least 128 MB.
func NewPreview(s string) string {
	pc := fmt.Sprintf(`least(coalesce(nullif((coalesce(%[1]s.live_settings, %[1]s.settings) ->> 'memoryBytes')::bigint, 0), %[2]d), %[2]d)`, s, proto.PreviewMemoryBytes)
	return fmt.Sprintf(`least(greatest(%[1]s / 2, %[2]d), %[1]s)::bigint`, pc, NewMinBytes)
}

// Copies is the SQL for how many copies of the part s book memory: 0 while
// it is paused (it does not run), 1 while it is scheduled (one run at a
// time, and it needs its memory free whenever it runs, #1724), else its
// replicas. Like the rest of the rule it reads the deployed settings, so a
// schedule saved and not yet deployed changes nothing.
func Copies(s string) string {
	return fmt.Sprintf(`(case when coalesce((coalesce(%[1]s.live_settings, %[1]s.settings) ->> 'paused')::boolean, false) then 0
		when coalesce(coalesce(%[1]s.live_settings, %[1]s.settings) ->> 'schedule', '') <> '' then 1
		else greatest(coalesce((coalesce(%[1]s.live_settings, %[1]s.settings) ->> 'replicas')::int, 1), 1) end)`, s)
}

// OnServer is the SQL for the bytes booked on the server whose id is the
// SQL expression server: every part there that is deployed or will be, and
// is not paused, for each copy that books (see Copies).
//
// A move's or restore's copy (restore_of) sits in its part's environment but
// runs on its restore's server when the restore names one (a move to B), so
// it books there and not on the environment's server (#1725).
//
// The server's own busiest moment (#2039): its parts are not all at their
// busiest in the same hour, so the parts with a measured week that run all
// the time (not kept full, not scheduled, not a restore's copy) count
// together, as the highest sum of their hour peaks in one hour over the
// Window, or their summed use now if higher, and TogetherPct more; never more
// than their own bookings added up, never less than the largest one (all
// its copies). Parts still learning, kept full, scheduled and restores' copies count
// their own booking on top.
func OnServer(server string) string {
	parts := fmt.Sprintf(`select bs.id, bs.workspace_id, %[1]s * %[2]s as book, %[2]s as copies,
			(bs.restore_of is null and bs.booked_why = 'measured' and bs.booked_peak_bytes is not null
				and not (bs.book_full and %[4]s > 0) and %[2]s > 0
				and coalesce(coalesce(bs.live_settings, bs.settings) ->> 'schedule', '') = '') as pooled,
			coalesce((select max(cs.mem_bytes) from container_samples cs
				where cs.service_id = bs.id and cs.at >= now() - interval '%[5]d seconds'), 0) as live
		from services bs join environments be on be.id = bs.environment_id
		where (bs.restore_of is null and be.server_id = %[3]s)
			or (bs.restore_of is not null and coalesce((select (r.detail ->> 'server')::uuid from restores r
				where r.workspace_id = bs.workspace_id and r.copies ->> bs.restore_of::text = bs.id::text
				and r.detail ->> 'server' <> '' limit 1), be.server_id) = %[3]s)`,
		Part("bs", "be"), Copies("bs"), server, Ceiling("bs", "be"), int(LiveWindow.Seconds()))
	// Each part's hour counts as its booking does (#1723, #2045): its largest copy's peak in
	// that hour, for each copy it runs. A deploy's new container beside the old one is the
	// same copy, not a second one, so a deploy hour does not count the part twice.
	busiest := fmt.Sprintf(`(select coalesce(max(t), 0) from (select sum(h.peak * h.copies) as t from (
			select cm.at, q.copies, max(cm.peak_bytes) as peak from copy_memory cm
			join servers cv on cv.id = cm.server_id
			join (%[1]s) q on q.id = cm.service_id and q.pooled and q.workspace_id = cv.workspace_id
			where cm.step = 3600 and cm.at >= now() - interval '%[2]d seconds' group by cm.service_id, q.copies, cm.at) h
			group by h.at) x)`, parts, int(Window.Seconds()))
	together := fmt.Sprintf(`((((greatest(coalesce(sum(p.live) filter (where p.pooled), 0), %[1]s))::bigint * %[2]d + %[3]d) / 100 + %[4]d) / %[5]d) * %[5]d`,
		busiest, 100+TogetherPct, 99, MinBytes-1, MinBytes)
	return fmt.Sprintf(`(select coalesce(sum(p.book) filter (where not p.pooled), 0)
		+ coalesce(least(sum(p.book) filter (where p.pooled), greatest(max(p.book) filter (where p.pooled), %[1]s)), 0)
		from (%[2]s) p)::bigint`, together, parts)
}

// Refresh works out every part's booking from the hour peaks of its copies
// over the last Window, and stores it. A part with no samples in the
// window (its server stopped reporting, say) keeps what it had: a missing
// sample never lowers a booking. One read and one write, whatever the
// number of parts.
func Refresh(ctx context.Context, q db.Querier, now time.Time) error {
	return refresh(ctx, q, now, nil)
}

// ForService refreshes one part's booking and returns it, for one copy.
func ForService(ctx context.Context, q db.Querier, id uuid.UUID, now time.Time) (int64, error) {
	if err := refresh(ctx, q, now, &id); err != nil {
		return 0, err
	}
	var b int64
	err := q.QueryRow(ctx, `select `+Part("s", "e")+` from services s join environments e on e.id = s.environment_id and e.workspace_id = s.workspace_id where s.id = $1`, id).Scan(&b)
	return b, err
}

func refresh(ctx context.Context, q db.Querier, now time.Time, only *uuid.UUID) error {
	// A part's time sampled is the minutes its hour rows cover (#1723): each
	// hour counts the most minutes any one copy was sampled in it, so two
	// hours a day apart are two hours, and copies side by side count once.
	// Only rows from a server of the part's own workspace count (#1727).
	rows, err := q.Query(ctx, `with c as (
			select m.service_id, v.workspace_id, m.at, max(m.peak_bytes) as peak, max(m.samples) as minutes from copy_memory m
			join servers v on v.id = m.server_id
			where m.step = 3600 and m.at >= $1 and ($2::uuid is null or m.service_id = $2)
			group by m.service_id, v.workspace_id, m.at),
		h as (select service_id, workspace_id, max(peak) as peak, sum(minutes)::bigint as minutes, max(at) as last from c group by service_id, workspace_id)
		select s.id, `+Ceiling("s", "e")+`, e.pull_request is not null, s.image, coalesce(s.settings -> 'database' ->> 'engine', ''), h.peak, h.minutes, h.last
		from services s join environments e on e.id = s.environment_id and e.workspace_id = s.workspace_id
		join h on h.service_id = s.id and h.workspace_id = s.workspace_id`, now.Add(-Window), only)
	if err != nil {
		return err
	}
	var ids []uuid.UUID
	var bytes, peaks []int64
	var whys []string
	var fresh []bool
	for rows.Next() {
		var id uuid.UUID
		var ceiling, peak int64
		var preview bool
		var image, engine string
		var minutes int64
		var last time.Time
		if err := rows.Scan(&id, &ceiling, &preview, &image, &engine, &peak, &minutes, &last); err != nil {
			rows.Close()
			return err
		}
		b, why := forPart(ceiling, preview, image, engine, &History{PeakBytes: peak, Span: time.Duration(minutes) * time.Minute})
		ids, bytes, peaks, whys = append(ids, id), append(bytes, b), append(peaks, peak), append(whys, why)
		fresh = append(fresh, now.Sub(last) <= Stale)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	// A part still learning (under a day) keeps a measured booking it had
	// (one with none yet stores its estimate: booked_why is null, #2045),
	// rather than fall back to an estimate. A part with no fresh rows (its
	// helper offline, or its samples stopped) may only rise: the week's
	// window sliding past its old peak is not the part using less
	// (Review Focus 1).
	_, err = q.Exec(ctx, `update services s set booked_bytes = n.bytes, booked_why = n.why, booked_peak_bytes = n.peak, booked_at = $5
		from unnest($1::uuid[], $2::bigint[], $3::text[], $4::bigint[], $6::bool[]) as n(id, bytes, why, peak, fresh)
		where s.id = n.id and not (n.why <> 'measured' and coalesce(s.booked_why, '') = 'measured')
		and (n.fresh or s.booked_peak_bytes is null or n.peak > s.booked_peak_bytes)`, ids, bytes, whys, peaks, now, fresh)
	return err
}
