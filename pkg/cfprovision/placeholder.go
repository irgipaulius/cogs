package cfprovision

import (
	_ "embed"
	"html"
	"strings"
	"unicode"
)

//go:embed placeholder.html
var placeholderTemplate string

func renderPlaceholderPage(appName string) string {
	return strings.ReplaceAll(placeholderTemplate, "{{APP}}", html.EscapeString(appName))
}

// placeholderDisplayName is a short, human name for the waiting page: the
// first DNS label of the page host, or the worker name if that label is empty
// or generic.
func placeholderDisplayName(workerName, pageHost string) string {
	host := strings.ToLower(strings.TrimSpace(pageHost))
	if h, _, ok := strings.Cut(host, ":"); ok {
		host = h
	}
	host = strings.TrimSuffix(host, ".")
	label := host
	if i := strings.IndexByte(host, '.'); i > 0 {
		label = host[:i]
	}
	if label == "" || label == "www" || label == "localhost" {
		label = strings.TrimSpace(workerName)
	}
	if label == "" {
		return "This app"
	}
	if prettyLowerToken(label) {
		return strings.ToUpper(label[:1]) + label[1:]
	}
	return label
}

func prettyLowerToken(s string) bool {
	if s == "" || !unicode.IsLower(rune(s[0])) {
		return false
	}
	for _, r := range s {
		if !unicode.IsLower(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
