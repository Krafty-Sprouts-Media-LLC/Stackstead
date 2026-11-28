package compose_test

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
)

// #746: a required secret the file asks for is made on import, in the format
// the app reads. Laravel's APP_KEY is base64: and 32 random bytes; other
// secrets are 48 random letters and digits, as Add an app makes them.
func TestPlan_ListsRequiredSecretsToMake(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: nginx:1.29
    environment:
      APP_KEY: ${APP_KEY:?set APP_KEY}
      DB_PASSWORD: ${DB_PASSWORD}
      MEDIA_STORAGE: ${MEDIA_STORAGE:-server}
      SITE_NAME: literal
      API_TOKEN: abc123
`), nil)
	var names []string
	for _, s := range p.Secrets {
		names = append(names, s.Name+"="+s.Kind)
	}
	want := []string{"APP_KEY=app-key", "DB_PASSWORD=password"}
	if !slices.Equal(names, want) {
		t.Fatalf("secrets to make = %v, want %v (optional, literal and non-secret names are left out)", names, want)
	}
}

func TestPlan_SecretsAreListedOncePerName(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: nginx:1.29
    environment:
      DB_PASSWORD: ${DB_PASSWORD}
  worker:
    image: nginx:1.29
    environment:
      DB_PASSWORD: ${DB_PASSWORD}
`), nil)
	if len(p.Secrets) != 1 {
		t.Fatalf("secrets = %v, want DB_PASSWORD once", p.Secrets)
	}
}

func TestMakeSecret_Formats(t *testing.T) {
	key, err := compose.MakeSecret(compose.KindAppKey)
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := strings.CutPrefix(key, "base64:")
	if !ok {
		t.Fatalf("app key = %q, want the base64: prefix", key)
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(b) != 32 {
		t.Fatalf("app key decodes to %d bytes (err %v), want 32", len(b), err)
	}

	pw, err := compose.MakeSecret(compose.KindPassword)
	if err != nil {
		t.Fatal(err)
	}
	if len(pw) != 48 {
		t.Fatalf("password length = %d, want 48", len(pw))
	}
	for _, c := range pw {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", c) {
			t.Fatalf("password %q has %q, want letters and digits only", pw, c)
		}
	}
	again, _ := compose.MakeSecret(compose.KindPassword)
	if again == pw {
		t.Fatal("two passwords are equal; they must be random")
	}
}
