package dbEngine

import (
	"reflect"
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
