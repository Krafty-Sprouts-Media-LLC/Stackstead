// A notification channel that cannot deliver: notify reports it through
// Deps.Trouble and Deps.Fine, and these open and clear its alert. The alert
// wakes, and goes through every other channel, never the failing one.
package alerts

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// ChannelTrouble opens (or keeps current) the "Channel not delivering" alert
// of ch, saying why. It is notify.Deps.Trouble.
func (e *Engine) ChannelTrouble(ctx context.Context, ch notify.Channel, reason string) {
	err := e.Raise(ctx, Alert{WorkspaceID: ch.WorkspaceID, Kind: KindChannelFailing, SubjectKind: "notification-channel", SubjectID: ch.ID,
		Name: ch.Name, Severity: Outage,
		Title:   "Not delivering: " + ch.Name,
		What:    ch.Name + " could not deliver: " + reason + ".",
		Matters: "Alerts that should reach you there are not arriving. Nothing else is lost: every alert is still in the dashboard.",
		Todo:    "Open Settings, Where alerts go, put it right and send a test.",
		Link:    channelsLink(ch)})
	if err != nil {
		e.logf("alerts: channel %s not delivering: %v", ch.Name, err)
	}
}

// ChannelFine clears ch's "Channel not delivering" alert: it delivers
// again, or was removed. It is notify.Deps.Fine.
func (e *Engine) ChannelFine(ctx context.Context, ch notify.Channel) {
	if err := e.Clear(ctx, ch.WorkspaceID, KindChannelFailing, ch.ID); err != nil {
		e.logf("alerts: channel %s delivers again: %v", ch.Name, err)
	}
}

// channelsLink is where a channel is put right: the workspace's settings,
// or the control server's own.
func channelsLink(ch notify.Channel) string {
	if ch.WorkspaceID == nil {
		return "/"
	}
	return "/w/" + ch.WorkspaceID.String() + "/settings/alerts"
}
