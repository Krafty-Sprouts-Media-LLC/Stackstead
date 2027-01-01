package deploys

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// An outside preview keeps Stackstead's own values but never the
// workspace's mail login or the dashboard's address, which Stackstead also
// fills (Opus review of step 4c-2b).
func TestStackOwnOnly_NoMailLogin(t *testing.T) {
	res := variables.Resolved{
		Env:     map[string]string{variables.PanelURL: "https://panel.example", "DATABASE_URL": "postgres://pv", "MAIL_PASSWORD": "m", "SMTP_PASS": "m", "MAIL_HOST": "h", "API_KEY": "k"},
		Sources: map[string]variables.Source{variables.PanelURL: variables.FromAutomatic, "DATABASE_URL": variables.FromAutomatic, "MAIL_PASSWORD": variables.FromAutomatic, "SMTP_PASS": variables.FromAutomatic, "MAIL_HOST": variables.FromAutomatic, "API_KEY": variables.FromService},
		Secret:  map[string]bool{"DATABASE_URL": true, "MAIL_PASSWORD": true, "SMTP_PASS": true, "API_KEY": true},
	}
	out := stackOwnOnly(res)
	if len(out.Env) != 1 || out.Env["DATABASE_URL"] != "postgres://pv" || !out.Secret["DATABASE_URL"] {
		t.Fatalf("kept %v", out.Env)
	}
}
