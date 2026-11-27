package appcfg

import (
	"strings"
	"testing"
	"time"
)

func TestParseTodo(t *testing.T) {
	a, err := Parse(`
# comment
name = "todo"
deploy_mode = "push"
kind = "split"
zone = "hyperreader.eu"
page_subdomain = "todo"
api_subdomain = "todo-api"
port = 18787
attachments = true
tunnel_name = "cogs-todo-app"
`)
	if err != nil {
		t.Fatal(err)
	}
	if a.Port != 18787 || a.Zone != "hyperreader.eu" || !a.Attachments {
		t.Fatalf("%+v", a)
	}
	if got := a.APIHost(); got != "todo-api.hyperreader.eu" {
		t.Fatal(got)
	}
	if a.KindManifest() != "" || a.TunnelName != "cogs-todo-app" {
		t.Fatalf("%+v", a)
	}
}

func TestParseBackupKeys(t *testing.T) {
	a, err := Parse(`name = "todo"
backup = true
backup_every = "6h"
backup_keep = 14
backup_dir = ".cogs/backups"
`)
	if err != nil {
		t.Fatal(err)
	}
	b, err := a.NormalizeBackup()
	if err != nil {
		t.Fatal(err)
	}
	if !b.Enabled || b.Keep != 14 || b.Every != 6*time.Hour {
		t.Fatalf("%+v", b)
	}
}

func TestBackupEveryTooShort(t *testing.T) {
	a, err := Parse(`name = "x"
backup = true
backup_every = "5m"
`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.NormalizeBackup(); err == nil {
		t.Fatal("expected error for short interval")
	}
}

func TestParseCombined(t *testing.T) {
	a, err := Parse("name = \"admin\"\nkind = \"combined\"\nzone = \"hyperreader.eu\"\npage_subdomain = \"cogs-admin\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if a.APIHost() != "cogs-admin.hyperreader.eu" {
		t.Fatal(a.APIHost())
	}
}

func TestParseRequires(t *testing.T) {
	a, err := Parse("name = \"x\"\nrequires_check = [\"python3\", \"-c\", \"import sqlite3\"]\nrequires_freebsd = \"py311-sqlite3 py311-numpy\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Requires.Check) != 3 || strings.Join(a.Requires.Packages["freebsd"], ",") != "py311-sqlite3,py311-numpy" {
		t.Fatalf("%+v", a.Requires)
	}
	if _, err := Parse("name = \"x\"\nrequires_freebsd = \"ok; rm -rf /\"\n"); err == nil {
		t.Fatal("shell text accepted as a package name")
	}
	if _, err := Parse("name = \"x\"\nrequires_windows = \"x\"\n"); err == nil {
		t.Fatal("unknown os accepted")
	}
}
