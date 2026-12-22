package main

import (
	_ "embed"
	"strings"
)

// Vendored CC0 list. Checks are local and do not send addresses to third parties.
//
//go:embed disposable/disposable_email_blocklist.conf
var disposableDomains string

var blockedDomains = func() map[string]struct{} {
	domains := make(map[string]struct{})
	for domain := range strings.FieldsSeq(disposableDomains) {
		domains[domain] = struct{}{}
	}
	return domains
}()

// Match whole DNS labels, including subdomains. Syntax validation remains
// separate so a list update cannot lock an existing user out of their account.
func disposableEmail(address string) bool {
	_, domain, ok := strings.Cut(strings.ToLower(strings.TrimSpace(address)), "@")
	for ok {
		if _, found := blockedDomains[domain]; found {
			return true
		}
		_, domain, ok = strings.Cut(domain, ".")
	}
	return false
}
