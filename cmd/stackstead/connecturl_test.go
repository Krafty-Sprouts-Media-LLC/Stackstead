// Tests for the address db connect prints: an imported database's own user
// and name, its password escaped, the placeholder shown as it is.
package main

import "testing"

func TestConnectURLUsesTheDatabasesUser(t *testing.T) {
	for _, c := range []struct {
		d    dbInfo
		pw   string
		want string
	}{
		{dbInfo{Engine: "postgres"}, "abc", "postgresql://app:abc@localhost:5433/app"},
		{dbInfo{Engine: "postgres", User: "shop", DB: "orders"}, "p@ss:w/rd", "postgresql://shop:p%40ss%3Aw%2Frd@localhost:5433/orders"},
		{dbInfo{Engine: "postgres"}, "<ask an admin for the password>", "postgresql://app:<ask an admin for the password>@localhost:5433/app"},
		{dbInfo{Engine: "redis"}, "a b", "redis://:a%20b@localhost:5433/0"},
	} {
		if got := connectURL(c.d, c.pw, 5433); got != c.want {
			t.Errorf("connectURL(%+v, %q) = %q, want %q", c.d, c.pw, got, c.want)
		}
	}
}
