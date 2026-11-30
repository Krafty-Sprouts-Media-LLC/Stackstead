// #1100: a Redis's keys are counted in every numbered database, not db0
// alone, so a restore test of an app that keeps its keys in db1 sees them.
package agent

import "testing"

func TestKeyspaceKeys(t *testing.T) {
	n, err := keyspaceKeys("# Keyspace\r\ndb0:keys=4,expires=0,avg_ttl=0\r\ndb1:keys=1200,expires=3,avg_ttl=10\r\n")
	if err != nil || n != 1204 {
		t.Fatalf("two databases = %d, %v; want 1204", n, err)
	}
	if n, err := keyspaceKeys("# Keyspace\r\n"); err != nil || n != 0 {
		t.Fatalf("an empty Redis = %d, %v; want 0", n, err)
	}
	if _, err := keyspaceKeys("NOAUTH Authentication required.\n"); err == nil {
		t.Fatal("an answer without the keyspace counted as 0 keys")
	}
}
