package notify

// The sending domain's records, checked (Phase 10, mail, design section 3).
// Stackstead only looks them up, as TXT records, and never adds, changes or
// removes one: they belong to the domain and its provider. Not found is not
// always missing: SPF is often on the provider's return-path domain, and a
// DKIM key sits under a selector only the provider knows. So SPF is looked
// up on the return path the person names (else the From domain), DKIM only
// under the selector they name, and a record that cannot be looked up is
// "not checked", never "missing".

import (
	"context"
	"errors"
	"net"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// A record's state.
const (
	RecordOK         = "ok"
	RecordMissing    = "missing"
	RecordNotChecked = "not-checked"
)

// Resolver looks up TXT records; *net.Resolver is one.
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// Records is what the sending domain's records were found to be.
type Records struct {
	ReturnPath string     `json:"returnPath"`
	Selector   string     `json:"selector"`
	SPF        string     `json:"spf"`
	DKIM       string     `json:"dkim"`
	DMARC      string     `json:"dmarc"`
	CheckedAt  *time.Time `json:"checkedAt"`
}

// lookupTimeout bounds each lookup.
const lookupTimeout = 5 * time.Second

// CheckRecords looks up the records of the domain mail is sent from: SPF on
// returnPath when named, else on from's domain; DKIM at
// <selector>._domainkey.<from's domain>, only with a selector; DMARC at
// _dmarc.<from's domain>.
func CheckRecords(ctx context.Context, r Resolver, from, returnPath, selector string) Records {
	rec := Records{ReturnPath: returnPath, Selector: selector, SPF: RecordNotChecked, DKIM: RecordNotChecked, DMARC: RecordNotChecked}
	domain := fromDomain(from)
	if domain == "" {
		return rec
	}
	spfAt := domain
	if returnPath != "" {
		spfAt = returnPath
	}
	rec.SPF = lookup(ctx, r, spfAt, func(t string) bool { return hasPrefixFold(t, "v=spf1") })
	if selector != "" {
		rec.DKIM = lookup(ctx, r, selector+"._domainkey."+domain, dkimKey.MatchString)
	}
	rec.DMARC = lookup(ctx, r, "_dmarc."+domain, func(t string) bool { return hasPrefixFold(t, "v=DMARC1") })
	return rec
}

// dkimKey is a DKIM record's public key, "p=" with something after it (an
// empty p= is a revoked key).
var dkimKey = regexp.MustCompile(`(^|;)\s*p=[A-Za-z0-9+/]`)

// lookup is ok when a TXT record at name passes is, missing when the name
// has none that does (or does not exist), and not checked when the lookup
// itself failed.
func lookup(ctx context.Context, r Resolver, name string, is func(string) bool) string {
	c, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	txts, err := r.LookupTXT(c, name)
	if err != nil {
		var de *net.DNSError
		if errors.As(err, &de) && de.IsNotFound {
			return RecordMissing
		}
		return RecordNotChecked
	}
	for _, t := range txts {
		if is(strings.TrimSpace(t)) {
			return RecordOK
		}
	}
	return RecordMissing
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// fromDomain is the domain of a From address, "" when it has none.
func fromDomain(from string) string {
	a, err := mail.ParseAddress(from)
	if err != nil {
		return ""
	}
	at := strings.LastIndexByte(a.Address, '@')
	if at < 0 {
		return ""
	}
	return strings.ToLower(a.Address[at+1:])
}

// GetRecords is a mail service's records as last checked; states are "not
// checked" before the first check.
func GetRecords(ctx context.Context, q db.Querier, mailID uuid.UUID) (Records, error) {
	rec := Records{SPF: RecordNotChecked, DKIM: RecordNotChecked, DMARC: RecordNotChecked}
	var spf, dkim, dmarc *string
	err := q.QueryRow(ctx, `select return_path, dkim_selector, spf, dkim, dmarc, checked_at from mail_records where mail_id = $1`, mailID).
		Scan(&rec.ReturnPath, &rec.Selector, &spf, &dkim, &dmarc, &rec.CheckedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return rec, nil
	}
	if err != nil {
		return rec, err
	}
	for _, p := range []struct {
		dst *string
		v   *string
	}{{&rec.SPF, spf}, {&rec.DKIM, dkim}, {&rec.DMARC, dmarc}} {
		if p.v != nil {
			*p.dst = *p.v
		}
	}
	return rec, nil
}

// checkAndStore checks one mail service's records and keeps the result.
func checkAndStore(ctx context.Context, q db.Querier, r Resolver, m *Mail, now time.Time) error {
	var returnPath, selector string
	err := q.QueryRow(ctx, `select return_path, dkim_selector from mail_records where mail_id = $1`, m.ID).Scan(&returnPath, &selector)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	rec := CheckRecords(ctx, r, m.From, returnPath, selector)
	_, err = q.Exec(ctx, `insert into mail_records (mail_id, return_path, dkim_selector, spf, dkim, dmarc, checked_at)
		values ($1, $2, $3, $4, $5, $6, $7)
		on conflict (mail_id) do update set spf = $4, dkim = $5, dmarc = $6, checked_at = $7`,
		m.ID, returnPath, selector, rec.SPF, rec.DKIM, rec.DMARC, now)
	return err
}

// CheckAllRecords checks the records of every mail service. Run it hourly.
func CheckAllRecords(ctx context.Context, q db.Querier, r Resolver, now time.Time) error {
	rows, err := q.Query(ctx, `select workspace_id from notification_mail`)
	if err != nil {
		return err
	}
	wss, err := pgx.CollectRows(rows, pgx.RowTo[*uuid.UUID])
	if err != nil {
		return err
	}
	var errs []error
	for _, ws := range wss {
		m, err := GetMail(ctx, q, ws)
		if err == nil && m != nil {
			err = checkAndStore(ctx, q, r, m, now)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// hostName is a DNS name: letters, digits, hyphens and dots.
var hostName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// dkimSelector is a DKIM selector: one or more DNS labels.
var dkimSelector = regexp.MustCompile(`^[a-z0-9]([a-z0-9_-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9_-]{0,61}[a-z0-9])?)*$`)

// recordsInput is where to look, as the Mail section sends it.
type recordsInput struct {
	ReturnPath string `json:"returnPath"`
	Selector   string `json:"selector"`
}

// setRecords saves where to look up the records and checks them at once
// when a resolver is set.
func (d *Deps) setRecords(ctx context.Context, tx pgx.Tx, ws *uuid.UUID, in recordsInput) (activity.Entry, error) {
	m, err := GetMail(ctx, tx, ws)
	if err != nil {
		return activity.Entry{}, err
	}
	if m == nil {
		return activity.Entry{}, actions.Invalid("Set up the mail service first.")
	}
	in.ReturnPath = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(in.ReturnPath)), ".")
	in.Selector = strings.ToLower(strings.TrimSpace(in.Selector))
	if in.ReturnPath != "" && !hostName.MatchString(in.ReturnPath) {
		return activity.Entry{}, actions.Invalid("Enter the return-path domain as a name, for example bounce.example.com, or leave it empty.")
	}
	if in.Selector != "" && !dkimSelector.MatchString(in.Selector) {
		return activity.Entry{}, actions.Invalid("Enter the DKIM selector your provider gave, for example zmail, or leave it empty.")
	}
	if _, err := tx.Exec(ctx, `insert into mail_records (mail_id, return_path, dkim_selector) values ($1, $2, $3)
		on conflict (mail_id) do update set return_path = $2, dkim_selector = $3`, m.ID, in.ReturnPath, in.Selector); err != nil {
		return activity.Entry{}, err
	}
	if d.Resolver != nil {
		if err := checkAndStore(ctx, tx, d.Resolver, m, d.now()); err != nil {
			return activity.Entry{}, err
		}
	}
	return activity.Entry{Summary: "Set where the mail records are looked up" + recordsWhere(in) + ". Stackstead only looks them up.",
		TargetKind: "notification-mail", TargetID: m.ID.String()}, nil
}

func recordsWhere(in recordsInput) string {
	var parts []string
	if in.ReturnPath != "" {
		parts = append(parts, "return path "+in.ReturnPath)
	}
	if in.Selector != "" {
		parts = append(parts, "DKIM selector "+in.Selector)
	}
	if len(parts) == 0 {
		return " (the From domain only)"
	}
	return " (" + strings.Join(parts, ", ") + ")"
}
