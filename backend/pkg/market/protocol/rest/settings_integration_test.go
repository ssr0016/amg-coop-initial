package rest_test

import (
	"testing"
	"time"
)

func TestOperationalSettings(t *testing.T) {
	f := newMarketFixture(t, 24*time.Hour)
	f.expect(t, 401, "GET", "/api/admin/settings", "", nil)
	f.expect(t, 403, "GET", "/api/admin/settings", f.member, nil)
	settings := readJSON[map[string]any](t, f.expect(t, 200, "GET", "/api/admin/settings", f.admin, nil))
	if settings["paymentMethod"] != "cod" || settings["currency"] != "PHP" || settings["returnWindow"] != "24h0m0s" || settings["returnsEnabled"] != true {
		t.Fatalf("unexpected settings: %+v", settings)
	}
}
