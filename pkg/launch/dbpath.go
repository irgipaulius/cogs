package launch

import "strings"

// DefaultDBPath is the COGS_DB_PATH (relative to the app dir) CoGS writes into a
// new app's .env: data/<app name>.db.
func DefaultDBPath(m Manifest) string {
	name := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		}
		return '-'
	}, strings.TrimSpace(m.Name))
	name = strings.Trim(name, "-")
	if name == "" {
		name = "app"
	}
	return "data/" + name + ".db"
}
