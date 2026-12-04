package siteadapter

import (
	"net/http/httptest"
	"testing"

	"github.com/touwaeriol/newapi-keyload/testutil/fakesite"
)

const (
	fakeAPIKey   = "sk-site-admin-key-123456"
	fakeUserID   = 7
	fakeUsername = "root"
	fakePassword = "site-password-987"
)

// newFakeSite starts the shared fake site (testutil/fakesite, also runnable as tools/fakesite).
func newFakeSite(t *testing.T, variant string) (*fakesite.Site, *httptest.Server) {
	t.Helper()
	site := fakesite.New(fakesite.Config{
		Variant: variant, APIKey: fakeAPIKey, UserID: fakeUserID, Username: fakeUsername, Password: fakePassword,
	})
	srv := httptest.NewServer(site)
	t.Cleanup(srv.Close)
	return site, srv
}
