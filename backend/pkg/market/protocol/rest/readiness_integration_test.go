package rest_test

import "testing"

func TestReadiness(t *testing.T) {
	f := newCatalogFixture(t)
	f.expect(t, 200, "GET", "/readyz", "", nil)
	if err := f.db.Close(); err != nil {
		t.Fatal(err)
	}
	f.expect(t, 503, "GET", "/readyz", "", nil)
	f.expect(t, 200, "GET", "/healthz", "", nil)
}
