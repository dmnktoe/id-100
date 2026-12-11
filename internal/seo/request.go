package seo

import (
	"os"
	"strings"
)

// BaseURL returns the public origin of the site, without a trailing slash, for canonical URLs,
// Open Graph tags and the sitemap. The configured BASE_URL wins: the Host and X-Forwarded-Host
// headers are chosen by the client and would let a request put a foreign domain into them.
// Without a configured value the host of the request is used.
func BaseURL(scheme, host string) string {
	if configured := strings.TrimRight(os.Getenv("BASE_URL"), "/"); configured != "" {
		return configured
	}
	return scheme + "://" + host
}
