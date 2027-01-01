package backups

import "testing"

// The password never reaches a tool's command line, whatever form the address has.
func TestPgTarget(t *testing.T) {
	for _, c := range []struct{ dsn, target, password string }{
		{"postgres://u:pw@h:5432/db?sslmode=disable", "postgres://u@h:5432/db?sslmode=disable", "pw"},
		{"postgres://u@h/db?password=S3cret&sslmode=disable", "postgres://u@h/db?sslmode=disable", "S3cret"},
		{"host=localhost user=stackstead password=S3cret dbname=stackstead", "host=localhost user=stackstead dbname=stackstead", "S3cret"},
		{`host = h password='it\'s a \\ secret' dbname='my db'`, `host=h dbname='my db'`, `it's a \ secret`},
		{"host=h dbname=d", "host=h dbname=d", ""},
	} {
		if target, password := pgTarget(c.dsn); target != c.target || password != c.password {
			t.Errorf("%s = %q, %q", c.dsn, target, password)
		}
	}
}
