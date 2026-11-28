package compose_test

import (
	"slices"
	"testing"
)

// #745: ${NAME:-default} is optional and kept as a reference; ${NAME:?message}
// and ${NAME} are required.
func TestPlan_DefaultsAreOptional(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: nginx:1.29
    environment:
      MEDIA_STORAGE: ${MEDIA_STORAGE:-server}
      APP_KEY: ${APP_KEY:?set APP_KEY}
      DB_URL: postgres://${DB_HOST}/app
`), nil)
	web := svc(p, "web")
	if web == nil {
		t.Fatal("web not imported")
	}
	if !slices.Equal(web.Settings.RequiredVars, []string{"APP_KEY", "DB_HOST"}) {
		t.Fatalf("required = %v, want APP_KEY and DB_HOST only", web.Settings.RequiredVars)
	}
	for _, v := range web.Vars {
		if v.Name == "MEDIA_STORAGE" && (v.Value != "${MEDIA_STORAGE:-server}" || !v.Expand) {
			t.Fatalf("MEDIA_STORAGE = %+v, want the reference with its default", v)
		}
	}
}
