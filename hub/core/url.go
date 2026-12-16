package core

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
)

func ValidateAPIURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return "", errors.New("enter a server root URL without a path, query, or credentials")
	}
	if u.Scheme != "https" {
		host := u.Hostname()
		if u.Scheme != "http" || (host != "localhost" && net.ParseIP(host) == nil || net.ParseIP(host) != nil && !net.ParseIP(host).IsLoopback()) {
			return "", errors.New("HTTPS is required except for localhost development")
		}
	}
	return strings.TrimRight(raw, "/"), nil
}

// A provider redirect is not an approved change of API origin. Reject rather
// than risk forwarding credentials, accepting a downgraded transport or
// silently following a redirect to a different package.
func RejectRedirect(req *http.Request, via []*http.Request) error {
	return errors.New("server redirects are not allowed; configure the final API origin")
}
