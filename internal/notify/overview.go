// Where an outage goes right now, in one sentence: the channels that take
// Wake me and the people who hear it by email. Settings, an app's
// Notifications section and Home say it, and say so in the warning colour
// when it reaches nobody (spec sections 9 and 12).
package notify

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Reach is a channel an outage goes to.
type Reach struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Kind string    `json:"kind"`
}

// Hearer is a person an outage reaches by email.
type Hearer struct {
	UserID uuid.UUID `json:"userId"`
	Email  string    `json:"email"`
}

// OutageReach is where an outage goes right now.
type OutageReach struct {
	Channels []Reach  `json:"channels"`
	People   []Hearer `json:"people"`
	// Others are the email channel's other addresses, when they take Wake me.
	Others   string `json:"others"`
	Nobody   bool   `json:"nobody"`
	Sentence string `json:"sentence"`

	anyChannel, mailReady bool
}

// Overview is where an outage of the workspace (the installation when ws
// is nil) goes right now.
func Overview(ctx context.Context, q db.Querier, ws *uuid.UUID) (OutageReach, error) {
	return reachOf(ctx, q, ws, Route{Level: Wake})
}

// reachOf is where a message on route r goes now.
func reachOf(ctx context.Context, q db.Querier, ws *uuid.UUID, r Route) (OutageReach, error) {
	o := OutageReach{Channels: []Reach{}, People: []Hearer{}}
	chs, err := Channels(ctx, q, ws)
	if err != nil {
		return o, err
	}
	var email *Channel
	for i, c := range chs {
		if !c.On || c.PausedAt != nil {
			continue
		}
		if c.Kind == KindEmail {
			email = &chs[i]
			continue
		}
		for _, l := range c.Levels {
			if l == r.Level {
				o.Channels = append(o.Channels, Reach{ID: c.ID, Name: c.Name, Kind: c.Kind})
			}
		}
	}
	mailReady := false
	if m, err := GetMail(ctx, q, ws); err == nil && m != nil {
		mailReady = true
	}
	if email != nil && mailReady {
		ps, err := Recipients(ctx, q, ws, r)
		if err != nil {
			return o, err
		}
		for _, p := range ps {
			o.People = append(o.People, Hearer{UserID: p.UserID, Email: p.Email})
		}
		sort.Slice(o.People, func(i, j int) bool { return o.People[i].Email < o.People[j].Email })
		emails := make([]string, len(o.People))
		for i, p := range o.People {
			emails[i] = p.Email
		}
		for _, l := range email.Levels {
			if l == r.Level {
				// As sent: not an address that is already a person's (issue 490).
				o.Others = without(email.Config["others"], emails)
			}
		}
	}
	o.Nobody = len(o.Channels) == 0 && len(o.People) == 0 && o.Others == ""
	what := "An outage"
	if r.Level == Today {
		what = "A problem that can wait for the morning"
	}
	o.Sentence = sentence(o, what, r.Level == Wake, len(chs) > 0, mailReady)
	o.anyChannel, o.mailReady = len(chs) > 0, mailReady
	return o, nil
}

// sentence says o in words: "An outage reaches Krafty ops on Telegram and
// email to owner@example.com, at any hour."
// what is the subject ("An outage"); anyHour adds ", at any hour".
func sentence(o OutageReach, what string, anyHour, anyChannel, mailReady bool) string {
	verb := " reaches "
	if strings.HasSuffix(what, "outages") {
		verb = " reach "
	}
	if o.Nobody {
		switch {
		case !anyChannel && !mailReady:
			return what + verb + "nobody: no channel is on and email is not set up."
		case !mailReady:
			return what + verb + "nobody: no channel that is on takes it, and email is not set up."
		}
		return what + verb + "nobody: no channel that is on takes it, and nobody hears it by email."
	}
	var parts []string
	for _, c := range o.Channels {
		parts = append(parts, c.Name+" on "+kindWord(c.Kind))
	}
	var to []string
	for _, p := range o.People {
		to = append(to, p.Email)
	}
	if o.Others != "" {
		to = append(to, o.Others)
	}
	if len(to) > 0 {
		parts = append(parts, "email to "+and(to))
	}
	when := "."
	if anyHour {
		when = ", at any hour."
	}
	return what + verb + and(parts) + when
}

func kindWord(kind string) string {
	if kind == KindTelegram {
		return "Telegram"
	}
	return kind
}

// and joins words as a sentence does: "a", "a and b", "a, b and c".
func and(ws []string) string {
	switch len(ws) {
	case 0:
		return ""
	case 1:
		return ws[0]
	}
	return strings.Join(ws[:len(ws)-1], ", ") + " and " + ws[len(ws)-1]
}

// QuietNow is a workspace's quiet hours with whether it is quiet now and
// when that changes, for the settings screen.
type QuietNow struct {
	Quiet
	Now  bool       `json:"now"`
	Next *time.Time `json:"next"`
	Says string     `json:"says"`
}

// QuietState is z at t, in words: "Quiet now until 07:00." or "Not quiet
// now. It starts at 23:00."
func QuietState(z Quiet, t time.Time) QuietNow {
	out := QuietNow{Quiet: z}
	quiet, change := z.Next(t)
	if change.IsZero() {
		out.Says = "Quiet hours are off. Everything is sent when it happens."
		return out
	}
	out.Now, out.Next = quiet, &change
	at := change.In(z.Location()).Format("15:04")
	if quiet {
		out.Says = "Quiet now until " + at + "."
	} else {
		out.Says = fmt.Sprintf("Not quiet now. It starts at %s.", at)
	}
	return out
}

// AppSentence is where an app's outages go right now, in one sentence: the
// workspace's outage reach, quieter when the app matters less, and with
// the people added to it.
func AppSentence(ctx context.Context, q db.Querier, ws uuid.UUID, project uuid.UUID) (string, error) {
	var less bool
	if err := q.QueryRow(ctx, `select matters_less from projects where id = $1 and workspace_id = $2`, project, ws).Scan(&less); err != nil {
		return "", err
	}
	var mine []uuid.UUID
	rows, err := q.Query(ctx, `select user_id from project_people where project_id = $1`, project)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var id uuid.UUID
		if rows.Scan(&id) == nil {
			mine = append(mine, id)
		}
	}
	rows.Close()
	l := Wake
	if less {
		l = Today
	}
	o, err := reachOf(ctx, q, &ws, Route{Level: l, Mine: mine})
	if err != nil {
		return "", err
	}
	if !less {
		return sentence(o, "An outage of this app", true, o.anyChannel, o.mailReady), nil
	}
	if o.Nobody {
		return sentence(o, "This app matters less, and its outages", false, o.anyChannel, o.mailReady) + " Data at risk still wakes.", nil
	}
	return sentence(o, "This app matters less: after quiet hours, its outages", false, o.anyChannel, o.mailReady) + " Data at risk still wakes, at any hour.", nil
}
