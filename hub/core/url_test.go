package core

import "testing"

func TestURL(t *testing.T) {
	ok := []string{"", "https://hub.skellyr.uno", "http://127.0.0.1:8765", "http://localhost:8765"}
	for _, u := range ok {
		if _, err := ValidateAPIURL(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	bad := []string{"http://evil.com", "file:///C:/file", "https://user:pass@foo.bar", "https://foo.bar/hidden", "https://foo.bar?token=x", "http://192.168.1.2:8765"}
	for _, u := range bad {
		if _, err := ValidateAPIURL(u); err == nil {
			t.Errorf("accepted %s", u)
		}
	}
}

func TestRejectProviderRedirect(t *testing.T) {
	if RejectRedirect(nil, nil) == nil {
		t.Fatal("redirect accepted")
	}
}
