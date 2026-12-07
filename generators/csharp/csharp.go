// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package csharp generates C# data access code for Dapper from a database schema:
// one file per table with a row class and a repository.
//
// The code needs the Dapper package and the ADO.NET provider of the database:
// Npgsql, MySqlConnector, Microsoft.Data.Sqlite or Oracle.ManagedDataAccess.Core.
package csharp

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// Options of the generator.
type Options struct {
	Dst       string // output directory
	Namespace string // C# namespace of the generated classes
}

// Generate writes <Table>.cs for every table of s.
func Generate(s *schema.Schema, opt Options) error {
	parts := strings.Split(opt.Namespace, ".")
	for i, p := range parts {
		parts[i] = schema.Pascal(p)
	}
	opt.Namespace = strings.Join(parts, ".")
	if opt.Namespace == "" {
		opt.Namespace = "Db"
	}
	if err := os.MkdirAll(opt.Dst, 0o755); err != nil {
		return err
	}

	for _, t := range s.Tables {
		var buf bytes.Buffer
		if err := tpl.Execute(&buf, newTable(s, t, opt)); err != nil {
			return fmt.Errorf("%s: %w", t.Name, err)
		}
		if err := os.WriteFile(filepath.Join(opt.Dst, schema.Pascal(t.Name)+".cs"), buf.Bytes(), 0o644); err != nil {
			return err
		}
	}

	return nil
}

type column struct {
	schema.Column
	Prop, Param, Type, Default string
}

type table struct {
	schema.Table
	Namespace, Driver, Class string
	Columns                  []column
	Primary                  []column
	AutoIncrement            *column
	Select                   string
	Find, Update, Upsert     string
	Delete                   string
	InsertSQL                string // returns the new id when AutoIncrement != nil
	OracleReturning          bool
}

var keywords = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`abstract as base bool break byte case catch char checked class const continue
		decimal default delegate do double else enum event explicit extern false finally fixed float for foreach goto
		if implicit in int interface internal is lock long namespace new null object operator out override params
		private protected public readonly ref return sbyte sealed short sizeof stackalloc static string struct switch
		this throw true try typeof uint ulong unchecked unsafe ushort using virtual void volatile while`) {
		keywords[k] = true
	}
}

func newTable(s *schema.Schema, t schema.Table, opt Options) table {
	prefix := "@"
	if s.Driver == schema.Oracle {
		prefix = ":"
	}
	place := func(c schema.Column, _ int) string {
		p := prefix + schema.Pascal(c.Name)
		if s.Driver == schema.Postgres && c.Type == schema.JSON && c.Cast == "" {
			p = "CAST(" + p + " AS " + c.DBType + ")" // a string parameter is text for Npgsql
		}
		return p
	}
	st := s.SQL(t, place)

	res := table{
		Table:     t,
		Namespace: opt.Namespace,
		Driver:    s.Driver,
		Class:     schema.Pascal(t.Name),
		Select:    st.Select,
		Find:      st.Find.SQL,
		Update:    st.Update.SQL,
		Upsert:    st.Upsert.SQL,
		Delete:    st.Delete.SQL,
		InsertSQL: st.Insert.SQL,
	}
	if res.Class == "Repository" {
		res.Class += "Row"
	}

	for _, c := range t.Columns {
		col := column{Column: c, Prop: schema.Pascal(c.Name), Param: schema.Safe(schema.Camel(c.Name), keywords, "Value")}
		if col.Prop == res.Class {
			col.Prop += "Value" // a member cannot have the name of its class
		}
		col.Type, col.Default = csType(s.Driver, c)
		res.Columns = append(res.Columns, col)
		if c.Primary {
			res.Primary = append(res.Primary, col)
		}
	}
	for i := range res.Columns {
		if res.Columns[i].AutoIncrement && res.Columns[i].Primary {
			res.AutoIncrement = &res.Columns[i]
		}
	}

	if res.AutoIncrement != nil && st.Insert.SQL != "" {
		id := s.Ident(res.AutoIncrement.Name)
		switch s.Driver {
		case schema.MySQL:
			res.InsertSQL += "; SELECT LAST_INSERT_ID()"
		case schema.Oracle:
			res.InsertSQL += " RETURNING " + id + " INTO :NewId"
			res.OracleReturning = true
		default:
			res.InsertSQL += " RETURNING " + id
		}
	}

	return res
}

// csType returns the C# type of a column and the initializer of a non-nullable reference type.
func csType(driver string, c schema.Column) (string, string) {
	var (
		t   string
		ref bool
	)
	switch c.Type {
	case schema.Bool:
		t = "bool"
	case schema.Int16:
		t = pick(c.Unsigned, "ushort", "short")
	case schema.Int32:
		t = pick(c.Unsigned, "uint", "int")
	case schema.Int64:
		t = pick(c.Unsigned, "ulong", "long")
	case schema.Float32:
		t = "float"
	case schema.Float64:
		t = "double"
	case schema.Decimal:
		t = "decimal"
	case schema.Bytes:
		t, ref = "byte[]", true
	case schema.Date, schema.Timestamp, schema.TimestampTZ:
		t = "DateTime"
	case schema.Time:
		t = "TimeSpan"
	case schema.UUID:
		t = pick(driver == schema.Postgres, "Guid", "string")
		ref = t == "string"
	default: // text, json, casts
		t, ref = "string", true
	}

	if c.Array && c.Cast == "" {
		t, ref = t+"[]", true
	}

	switch {
	case c.Nullable:
		return t + "?", ""
	case !ref:
		return t, ""
	case strings.HasSuffix(t, "[]"):
		return t, " = [];"
	default:
		return t, ` = "";`
	}
}

func pick(cond bool, yes, no string) string {
	if cond {
		return yes
	}

	return no
}

// quote writes a C# verbatim string literal.
func quote(s string) string {
	return `@"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func comment(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

var tpl = template.Must(template.New("cs").Funcs(template.FuncMap{
	"quote": quote, "comment": comment,
	"args": func(cols []column) string {
		list := make([]string, len(cols))
		for i, c := range cols {
			list[i] = c.Type + " " + c.Param
		}
		return strings.Join(list, ", ")
	},
	"anon": func(cols []column) string {
		list := make([]string, len(cols))
		for i, c := range cols {
			list[i] = c.Prop + " = " + c.Param
		}
		return "new { " + strings.Join(list, ", ") + " }"
	},
}).Parse(`// <auto-generated>
// Generated by dbEngine generate_db -lang csharp from {{.Driver}} {{if .View}}view{{else}}table{{end}} '{{.Name}}'. Do not edit.
// </auto-generated>
#nullable enable

using System.Collections.Generic;
using System.ComponentModel.DataAnnotations.Schema;
using System.Data;
using System.Linq;
using System.Threading.Tasks;
using Dapper;

namespace {{.Namespace}};

/// <summary>Row of {{if .View}}view{{else}}table{{end}} {{.Name}}.{{with .Comment}} {{comment .}}{{end}}</summary>
[Table("{{.Name}}")]
public sealed class {{.Class}}
{
{{- range .Columns}}
    /// <summary>{{.DBType}}{{if .Primary}}, primary key{{end}}{{if .AutoIncrement}}, auto increment{{end}}{{if .Nullable}}, nullable{{end}}{{with .Comment}}: {{comment .}}{{end}}</summary>
    [Column("{{.Name}}")]
    public {{.Type}} {{.Prop}} { get; set; }{{.Default}}
{{- end}}
}

/// <summary>Data access for {{if .View}}view{{else}}table{{end}} {{.Name}} with Dapper.</summary>
public sealed class {{.Class}}Repository(IDbConnection db)
{
    static {{.Class}}Repository()
    {
        // map columns to properties by their [Column] names
        SqlMapper.SetTypeMap(typeof({{.Class}}), new CustomPropertyTypeMap(typeof({{.Class}}),
            (type, column) => type.GetProperties().FirstOrDefault(p =>
                string.Equals(p.GetCustomAttributes(false).OfType<ColumnAttribute>().FirstOrDefault()?.Name,
                    column, System.StringComparison.OrdinalIgnoreCase))!));
    }

    /// <summary>SELECT of all columns, to extend with WHERE, ORDER BY ...</summary>
    public const string SelectSql = {{quote .Select}};

    /// <summary>Returns all rows.</summary>
    public Task<IEnumerable<{{.Class}}>> SelectAllAsync(IDbTransaction? tx = null) =>
        db.QueryAsync<{{.Class}}>(SelectSql, transaction: tx);

    /// <summary>Returns the rows matching where (SQL after WHERE, with Dapper parameters).</summary>
    public Task<IEnumerable<{{.Class}}>> SelectAsync(string where, object? param = null, IDbTransaction? tx = null) =>
        db.QueryAsync<{{.Class}}>(SelectSql + " WHERE " + where, param, tx);
{{- if .Find}}

    public const string FindSql = {{quote .Find}};

    /// <summary>Returns the row with the primary key, or null.</summary>
    public Task<{{.Class}}?> FindAsync({{args .Primary}}, IDbTransaction? tx = null) =>
        db.QuerySingleOrDefaultAsync<{{.Class}}>(FindSql, {{anon .Primary}}, tx);
{{- end}}
{{- if .InsertSQL}}

    public const string InsertSql = {{quote .InsertSQL}};
{{- if .AutoIncrement}}

    /// <summary>Inserts row and returns the new {{.AutoIncrement.Name}}; row.{{.AutoIncrement.Prop}} is set too.</summary>
    public async Task<{{.AutoIncrement.Type}}> InsertAsync({{.Class}} row, IDbTransaction? tx = null)
    {
{{- if .OracleReturning}}
        var p = new DynamicParameters(row);
        p.Add("NewId", dbType: DbType.Int64, direction: ParameterDirection.Output);
        await db.ExecuteAsync(InsertSql, p, tx);
        row.{{.AutoIncrement.Prop}} = ({{.AutoIncrement.Type}})p.Get<long>("NewId");
{{- else}}
        row.{{.AutoIncrement.Prop}} = await db.ExecuteScalarAsync<{{.AutoIncrement.Type}}>(InsertSql, row, tx);
{{- end}}
        return row.{{.AutoIncrement.Prop}};
    }
{{- else}}

    /// <summary>Inserts row and returns the number of inserted rows.</summary>
    public Task<int> InsertAsync({{.Class}} row, IDbTransaction? tx = null) =>
        db.ExecuteAsync(InsertSql, row, tx);
{{- end}}
{{- end}}
{{- if .Update}}

    public const string UpdateSql = {{quote .Update}};

    /// <summary>Saves row by its primary key and returns the number of changed rows.</summary>
    public Task<int> UpdateAsync({{.Class}} row, IDbTransaction? tx = null) =>
        db.ExecuteAsync(UpdateSql, row, tx);
{{- end}}
{{- if .Upsert}}

    public const string UpsertSql = {{quote .Upsert}};

    /// <summary>Inserts row, or updates the row with the same {{range $i, $c := .Conflict}}{{if $i}}, {{end}}{{$c.Name}}{{end}}.</summary>
    public Task<int> UpsertAsync({{.Class}} row, IDbTransaction? tx = null) =>
        db.ExecuteAsync(UpsertSql, row, tx);
{{- end}}
{{- if .Delete}}

    public const string DeleteSql = {{quote .Delete}};

    /// <summary>Deletes the row with the primary key and returns the number of deleted rows.</summary>
    public Task<int> DeleteAsync({{args .Primary}}, IDbTransaction? tx = null) =>
        db.ExecuteAsync(DeleteSql, {{anon .Primary}}, tx);
{{- end}}
}
`))
