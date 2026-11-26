package dbEngine

import "testing"

const emailCheckDDL = `ALTER TABLE users
    ADD CONSTRAINT valid_email_check CHECK
        (email ~
         '^[a-zA-Z0-9.!#$%&''*+/=?^_` + "`" + `{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$')`

func TestParseAddConstraint(t *testing.T) {
	tests := []struct {
		ddl                  string
		table, name, define  string
		notValid, wantParsed bool
	}{
		{emailCheckDDL, "users", "valid_email_check",
			"CHECK\n        (email ~\n         '^[a-zA-Z0-9.!#$%&''*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$')",
			false, true},
		{`alter table if exists only public."Users" add constraint "Age Chk" check (age > 0) NOT VALID`,
			"Users", "Age Chk", "check (age > 0)", true, true},
		{`alter table users add constraint u_code unique (code)`, "users", "u_code", "unique (code)", false, true},
		{`alter table users add column x int`, "", "", "", false, false},
	}
	for _, tt := range tests {
		c, ok := parseAddConstraint(tt.ddl)
		if ok != tt.wantParsed {
			t.Fatalf("parsed=%v for %q", ok, tt.ddl)
		}
		if !ok {
			continue
		}
		if c.Table != tt.table || c.Name != tt.name || c.Define != tt.define || c.NotValid != tt.notValid {
			t.Errorf("got %+v", *c)
		}
	}
}
