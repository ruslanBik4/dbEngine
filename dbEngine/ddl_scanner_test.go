package dbEngine

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseCreateTable(t *testing.T) {
	tests := []struct {
		name        string
		ddl         string
		wantName    string
		wantColumns []string
		wantDefines []string
		wantConstr  int
	}{
		{
			name: "constraint in the middle and columns after it",
			ddl: `CREATE TABLE portfolio
(
    id          serial primary key,
    title       character varying(255) not null default '', -- title, short
    price       numeric(10, 2) default 0.00,
    tags        text[] default '{}'::text[],
    CONSTRAINT portfolio_title_uniq UNIQUE (title, price),
    created_at  timestamp with time zone default now() not null,
    source_link text default 'https://a.b/(x),y'
)`,
			wantName:    "portfolio",
			wantColumns: []string{"id", "title", "price", "tags", "created_at", "source_link"},
			wantDefines: []string{
				"serial primary key",
				"character varying(255) not null default ''",
				"numeric(10, 2) default 0.00",
				"text[] default '{}'::text[]",
				"timestamp with time zone default now() not null",
				"text default 'https://a.b/(x),y'",
			},
			wantConstr: 1,
		},
		{
			name: "if not exists, schema, quoted, check & foreign key",
			ddl: `create table if not exists public.portfolio (
  "User Name" varchar(10),
  amount int check (amount > 0),
  /* block, comment ( */
  user_id int,
  constraint fk_user foreign key (user_id) references users(id) on delete cascade,
  check (amount < 100),
  primary key (user_id, amount)
) partition by range (amount)`,
			wantName:    "portfolio",
			wantColumns: []string{`"User Name"`, "amount", "user_id"},
			wantDefines: []string{"varchar(10)", "int check (amount > 0)", "int"},
			wantConstr:  3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			def, ok := parseCreateTable(tt.ddl)
			if !ok {
				t.Fatal("not parsed")
			}
			if def.Name != tt.wantName {
				t.Errorf("name = %q, want %q", def.Name, tt.wantName)
			}
			names, defines := make([]string, 0), make([]string, 0)
			for _, c := range def.Columns {
				names = append(names, c.Name)
				defines = append(defines, c.Define)
			}
			if !reflect.DeepEqual(names, tt.wantColumns) {
				t.Errorf("columns = %q, want %q", names, tt.wantColumns)
			}
			if !reflect.DeepEqual(defines, tt.wantDefines) {
				t.Errorf("defines = %q, want %q", defines, tt.wantDefines)
			}
			if len(def.Constraints) != tt.wantConstr {
				t.Errorf("constraints = %q, want %d", def.Constraints, tt.wantConstr)
			}
		})
	}

	for _, ddl := range []string{
		"create or replace view v as select 1",
		"create table p_2026 partition of p for values from (1) to (2)",
		"comment on table portfolio is 'x'",
	} {
		if _, ok := parseCreateTable(ddl); ok {
			t.Errorf("must not parse %q", ddl)
		}
	}
}

func TestSplitStatements(t *testing.T) {
	ddl := `CREATE TABLE user_credits (id serial, note text default 'a;b');
-- user's comment; with semicolon
COMMENT ON TABLE user_credits IS 'credits of users for generating sites from Figma (projects/credits.go); the moves are in credit_moves';
COMMENT ON COLUMN user_credits.note IS 'it''s; ok';
/* block; comment */
CREATE FUNCTION f() RETURNS int AS $$ BEGIN RETURN 1; END $$ LANGUAGE plpgsql;
ALTER TABLE users ADD CONSTRAINT valid_email_check CHECK (email ~ '^[a-z0-9.!#$%&''*+/=?^_` + "`" + `{|}~-]+@[a-z]+$')`
	got := splitStatements(ddl)
	if len(got) != 5 {
		t.Fatalf("got %d statements: %q", len(got), got)
	}
	if !strings.HasSuffix(got[1], "the moves are in credit_moves'") || !strings.Contains(got[1], "COMMENT ON TABLE") {
		t.Errorf("comment statement broken: %q", got[1])
	}
	if !strings.HasSuffix(got[3], "LANGUAGE plpgsql") || !strings.HasSuffix(got[4], "$')") {
		t.Errorf("function or constraint broken: %q | %q", got[3], got[4])
	}
	// lines must be kept for line numbers in logs
	if n := strings.Count(strings.Join(got, ";"), "\n"); n != strings.Count(ddl, "\n") {
		t.Errorf("lines %d != %d", n, strings.Count(ddl, "\n"))
	}
}

func TestTrimLeadingComments(t *testing.T) {
	for _, tt := range []struct {
		in, want string
		lines    int
	}{
		{"\n-- user's comment; x\n/* a\n b */\n  COMMENT ON TABLE t IS 'x'", "COMMENT ON TABLE t IS 'x'", 4},
		{"\n-- only comment\n", "", 2},
		{"CREATE TABLE t (id int -- comment\n)", "CREATE TABLE t (id int -- comment\n)", 0},
		{"-- unterminated", "", 0},
	} {
		got, lines := trimLeadingComments(tt.in)
		if got != tt.want || lines != tt.lines {
			t.Errorf("trimLeadingComments(%q) = %q, %d; want %q, %d", tt.in, got, lines, tt.want, tt.lines)
		}
	}
}
