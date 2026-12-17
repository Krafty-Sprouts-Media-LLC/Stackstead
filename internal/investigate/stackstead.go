package investigate

// stackstead_version: Stackstead's own version and update state (#1903): the
// version the control server runs, the version that is ready, and the helpers'
// versions on the servers the caller may see. The release notes and how the
// last update ended are for instance admins, who are the people who can
// update.

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// maxNotes cuts release notes so one answer stays small.
const maxNotes = 4000

// HelperVersion is the version of one server's helper.
type HelperVersion struct {
	Server  string `json:"server"`
	Version string `json:"version"`
	// Behind is true when the helper runs a different version from the
	// control server; the rollout moves helpers to it by itself.
	Behind bool `json:"behind"`
}

func registerStackstead(reg *actions.Registry, d Deps) {
	reg.RegisterQuery(actions.Query{
		Name: "stackstead_version",
		Description: "Stackstead's own version and updates: the version the control server runs, whether a newer version is ready, and the version each helper runs on the servers you can see. " +
			"Instance admins also get the ready version and its date, the channel, when Stackstead last looked, that release's notes (what changes) and how the last update ended. Updates are installed on the control server's own page (the entry marked Control under Servers in the sidebar); name that page, do not guess another.",
		MinRole: tenancy.RoleViewer, Input: struct{}{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			if d.Update == nil {
				return map[string]any{"known": false, "untrusted_note": "This build does not report its update state."}, nil
			}
			st, err := d.Update(ctx)
			if err != nil {
				return nil, err
			}
			// Members get the running version and whether a newer one is ready;
			// the rest is for instance admins, who can update (control_info_handlers.go).
			out := map[string]any{"known": true, "running": st.Running, "newerReady": st.Offer != nil}
			if st.Running == "dev" {
				out["note"] = "This is a development build; it does not update itself."
			}
			if c.Actor.InstanceAdmin {
				out["channel"], out["checkedAt"] = st.Channel, st.CheckedAt
				if st.Offer != nil {
					out["readyVersion"], out["readyDate"] = st.Offer.Version, st.Offer.Date
					notes := st.Offer.Changelog
					if len(notes) > maxNotes {
						notes = strings.ToValidUTF8(notes[:maxNotes], "") + "\n[cut]"
					}
					out["untrusted_release_notes"] = notes
					out["mustInstallFirst"] = st.NeedsFirst
				}
				out["autoUpdate"] = st.Auto
				if st.CheckError != "" {
					out["untrusted_checkError"] = st.CheckError
				}
				if st.Last != nil {
					out["lastUpdate"] = map[string]any{"version": st.Last.Version, "from": st.Last.From, "outcome": st.Last.Outcome, "at": st.Last.At}
				}
			}
			list, err := visibleServices(ctx, tx, c)
			if err != nil {
				return nil, err
			}
			on := map[string]bool{}
			for _, t := range list {
				on[t.ServerID.String()] = true
			}
			rows, err := tx.Query(ctx, `select id::text, name, coalesce(agent_version, '') from servers
				where workspace_id = $1 and removed_at is null order by lower(name)`, c.WorkspaceID)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			helpers := []HelperVersion{}
			for rows.Next() {
				var id string
				var h HelperVersion
				if err := rows.Scan(&id, &h.Server, &h.Version); err != nil {
					return nil, err
				}
				if !on[id] {
					continue // a server running nothing the caller may see is not listed
				}
				h.Behind = st.Running != "" && st.Running != "dev" && h.Version != "" && h.Version != st.Running
				helpers = append(helpers, h)
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
			out["helpers"] = helpers
			return out, nil
		},
	})
}
