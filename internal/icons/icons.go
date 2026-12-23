// Package icons keeps the icon someone chose for an app or a server, and the
// workspace's logo (#2162): an uploaded image, one from the dashboard's own
// library, or initials on a colour. With none kept, the dashboard draws the
// first letter or the server symbol itself.
package icons

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// How an icon is made. Auto keeps nothing.
const (
	ModeAuto     = "auto"
	ModeUpload   = "upload"
	ModeLibrary  = "library"
	ModeInitials = "initials"
)

const (
	// Colors is how many background colours initials may have; the dashboard
	// holds the colours themselves (web/src/components/mark-library.ts).
	Colors = 8
	// maxPNG and maxSide bound an uploaded image. The dashboard sends 160 px.
	maxPNG  = 256 << 10
	maxSide = 256
)

// Glyphs are the library's icons, by the names the dashboard draws them from.
var Glyphs = []string{"wordpress", "laravel", "docker", "postgres", "redis", "valkey", "clickhouse", "github", "server",
	"cloud", "database", "terminal", "globe", "box", "rocket", "layers", "cpu", "zap", "chart", "files"}

// Icon is one chosen icon, as the dashboard reads it.
type Icon struct {
	// Kind is app, server or workspace; ID is the app's or the server's.
	Kind    string     `json:"kind"`
	ID      *uuid.UUID `json:"id,omitempty"`
	Name    string     `json:"name,omitempty"`
	Mode    string     `json:"mode"`
	Letters string     `json:"letters,omitempty"`
	Color   int        `json:"color"`
	Glyph   string     `json:"glyph,omitempty"`
	// Image names an uploaded image: its address changes with what it shows.
	Image string `json:"image,omitempty"`
}

// List returns the workspace's chosen icons. When all is false, an app's is
// left out unless the person sees the app.
func List(ctx context.Context, q db.Querier, ws uuid.UUID, all bool, visible []uuid.UUID) ([]Icon, error) {
	rows, err := q.Query(ctx, `select case when i.project_id is not null then 'app' when i.server_id is not null then 'server' else 'workspace' end,
			coalesce(i.project_id, i.server_id), coalesce(p.name, s.name, ''), i.mode, coalesce(i.letters, ''), coalesce(i.color, 0),
			coalesce(i.glyph, ''), coalesce(i.hash, '')
		from icons i left join projects p on p.id = i.project_id left join servers s on s.id = i.server_id
		where i.workspace_id = $1 and s.removed_at is null and (i.project_id is null or $2::bool or i.project_id = any($3))
		order by 1, 3`, ws, all, visible)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Icon, error) {
		var x Icon
		return x, r.Scan(&x.Kind, &x.ID, &x.Name, &x.Mode, &x.Letters, &x.Color, &x.Glyph, &x.Image)
	})
	if out == nil {
		out = []Icon{}
	}
	return out, err
}

// Image returns an uploaded image by its name, under the same rule as List.
func Image(ctx context.Context, q db.Querier, ws uuid.UUID, hash string, all bool, visible []uuid.UUID) ([]byte, bool, error) {
	var b []byte
	err := q.QueryRow(ctx, `select png from icons where workspace_id = $1 and hash = $2
		and (project_id is null or $3::bool or project_id = any($4)) limit 1`, ws, hash, all, visible).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	return b, err == nil, err
}

var errImage = actions.Invalid("This image could not be used. Choose a PNG, SVG, ICO or WebP file up to 2 MB.")

// redraw reads an uploaded PNG and writes it again as a square one, so only
// pixels are kept: nothing else that was in the file is stored or served.
func redraw(b []byte) ([]byte, error) {
	if len(b) == 0 || len(b) > maxPNG {
		return nil, errImage
	}
	// The size first: a small file can claim a huge picture.
	c, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || c.Width < 1 || c.Height < 1 || c.Width > maxSide || c.Height > maxSide {
		return nil, errImage
	}
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, errImage
	}
	side := max(c.Width, c.Height)
	dst := image.NewNRGBA(image.Rect(0, 0, side, side))
	at := image.Pt((side-c.Width)/2, (side-c.Height)/2)
	draw.Draw(dst, image.Rectangle{Min: at, Max: at.Add(src.Bounds().Size())}, src, src.Bounds().Min, draw.Src)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// initials returns one or two letters or digits, in capitals.
func initials(s string) (string, error) {
	r := []rune(strings.ToUpper(strings.TrimSpace(s)))
	bad := slices.ContainsFunc(r, func(x rune) bool { return !unicode.IsLetter(x) && !unicode.IsDigit(x) })
	if len(r) < 1 || len(r) > 2 || bad {
		return "", actions.Invalid("Give one or two letters or numbers.")
	}
	return string(r), nil
}

// RegisterActions adds icon.set: it changes how an app, a server or the
// workspace looks to everyone, so it takes the role that renames them.
func RegisterActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "icon.set", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ProjectID, ServerID *uuid.UUID
				Mode, Letters       string
				Color               int
				Glyph               string
				PNG                 []byte
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			what, entry := "the workspace's logo", activity.Entry{TargetKind: "workspace", TargetID: c.WorkspaceID.String()}
			switch {
			case in.ProjectID != nil && in.ServerID != nil:
				return actions.Result{}, actions.Invalid("Choose an app or a server, not both.")
			case in.ProjectID != nil:
				p, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, *in.ProjectID)
				if err != nil {
					return actions.Result{}, err
				}
				what, entry = p.Name+"'s icon", activity.Entry{TargetKind: "project", TargetID: p.ID.String()}
			case in.ServerID != nil:
				var name string
				err := tx.QueryRow(ctx, `select name from servers where workspace_id = $1 and id = $2 and removed_at is null`, c.WorkspaceID, *in.ServerID).Scan(&name)
				if errors.Is(err, pgx.ErrNoRows) {
					return actions.Result{}, projects.ErrNotFound
				}
				if err != nil {
					return actions.Result{}, err
				}
				what, entry = name+"'s icon", activity.Entry{TargetKind: "server", TargetID: in.ServerID.String()}
			}

			var letters, glyph, hash *string
			var color *int
			var pic []byte
			switch in.Mode {
			case ModeAuto:
				entry.Summary = "Put " + what + " back to automatic"
				_, err := tx.Exec(ctx, `delete from icons where workspace_id = $1 and project_id is not distinct from $2 and server_id is not distinct from $3`,
					c.WorkspaceID, in.ProjectID, in.ServerID)
				return actions.Result{Output: map[string]any{"ok": true}, Activity: entry}, err
			case ModeInitials:
				l, err := initials(in.Letters)
				if err != nil {
					return actions.Result{}, err
				}
				if in.Color < 0 || in.Color >= Colors {
					return actions.Result{}, actions.Invalid("Choose one of the colours.")
				}
				letters, color = &l, &in.Color
			case ModeLibrary:
				if !slices.Contains(Glyphs, in.Glyph) {
					return actions.Result{}, actions.Invalid("Choose one of the icons.")
				}
				glyph = &in.Glyph
			case ModeUpload:
				b, err := redraw(in.PNG)
				if err != nil {
					return actions.Result{}, err
				}
				sum := sha256.Sum256(b)
				h := hex.EncodeToString(sum[:])
				pic, hash = b, &h
			default:
				return actions.Result{}, actions.Invalid("Choose automatic, an upload, the library or initials.")
			}
			if _, err := tx.Exec(ctx, `insert into icons (workspace_id, project_id, server_id, mode, letters, color, glyph, png, hash)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				on conflict (workspace_id, project_id, server_id) do update set mode = excluded.mode, letters = excluded.letters,
					color = excluded.color, glyph = excluded.glyph, png = excluded.png, hash = excluded.hash, updated_at = now()`,
				c.WorkspaceID, in.ProjectID, in.ServerID, in.Mode, letters, color, glyph, pic, hash); err != nil {
				return actions.Result{}, err
			}
			entry.Summary = "Changed " + what
			return actions.Result{Output: map[string]any{"ok": true}, Activity: entry}, nil
		},
	})
}
