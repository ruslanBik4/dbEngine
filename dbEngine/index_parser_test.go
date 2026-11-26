package dbEngine

import "testing"

func TestParseCreateIndex(t *testing.T) {
	ind, ok := parseCreateIndex(`create unique index if not exists forms_name_idx ON fonts (name)`)
	if !ok || !ind.Unique || ind.Name != "forms_name_idx" || ind.Table != "fonts" || ind.Rest != "(name)" {
		t.Fatalf("%+v", ind)
	}
	ind, ok = parseCreateIndex("CREATE INDEX CONCURRENTLY \"Fonts Gin\" ON ONLY public.fonts USING gin (tags) WHERE deleted IS NULL")
	if !ok || ind.Unique || ind.Name != "Fonts Gin" || !ind.Only || ind.Rest != "USING gin (tags) WHERE deleted IS NULL" {
		t.Fatalf("%+v", ind)
	}
	if got := ind.sql(`"Fonts Gin"`, "fonts"); got != `CREATE INDEX "Fonts Gin" ON ONLY fonts USING gin (tags) WHERE deleted IS NULL` {
		t.Errorf("sql() = %q", got)
	}
	if _, ok := parseCreateIndex("create table x (id int)"); ok {
		t.Fatal("table parsed as index")
	}
}

func TestCreateExtensionAndRole(t *testing.T) {
	m := regCreateExtension.FindStringSubmatch(`CREATE EXTENSION IF NOT EXISTS citext WITH SCHEMA public VERSION '1.6'`)
	if m == nil || m[1] != "citext" || regExtVersion.FindStringSubmatch(m[2])[1] != "'1.6'" {
		t.Fatalf("%q", m)
	}
	if m := regCreateExtension.FindStringSubmatch(`create extension "uuid-ossp"`); m == nil || unquoteIdent(m[1]) != "uuid-ossp" || regExtVersion.MatchString(m[2]) {
		t.Fatalf("%q", m)
	}
	if m := regCreateRole.FindStringSubmatch("CREATE ROLE public_api WITH NOLOGIN"); m == nil || m[1] != "public_api" {
		t.Fatalf("%q", m)
	}
	if regCreateRole.MatchString("GRANT USAGE ON SCHEMA public TO public_api") {
		t.Fatal("grant matched as role")
	}
}
