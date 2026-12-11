package app

import (
	"strings"
	"testing"
)

func TestIsValidEmail(t *testing.T) {
	valid := []string{
		"du@beispiel.de",
		"first.last+tag@sub.example.org",
		"ümlaut@beispiel.de",
	}
	invalid := []string{
		"",
		"keine-adresse",
		"@beispiel.de",
		"du@",
		"du@localhost",
		"Name <du@beispiel.de>",
		"du@beispiel.de, andere@beispiel.de",
		"du@beispiel.de\r\nBcc: andere@beispiel.de",
		strings.Repeat("a", 250) + "@beispiel.de",
	}
	for _, email := range valid {
		if !isValidEmail(email) {
			t.Errorf("isValidEmail(%q) = false, want true", email)
		}
	}
	for _, email := range invalid {
		if isValidEmail(email) {
			t.Errorf("isValidEmail(%q) = true, want false", email)
		}
	}
}
