package dbEngine

import (
	"fmt"
	"go/types"
	"slices"
	"strings"

	"github.com/go-errors/errors"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ruslanBik4/logs"
)

func (p *ParserCfgDDL) updateTable(ddl string) bool {
	def, ok := parseCreateTable(ddl)
	if !ok {
		return false
	}

	if def.Name != p.Name() {
		p.err = errors.Errorf("bad table name '%s'", def.Name)
		return false
	}
	p.line++

	newNotNulls, sqlDefaults := p.chkColumns(def.Columns)

	if p.updDLL != nil {
		if len(newNotNulls) > 0 {
			p.writeNotNullColumns(newNotNulls)
		}

		p.writeColumns(p.updDLL.String() + sqlDefaults.String())

		p.updDLL = nil
		p.err = nil

		if err := p.Table.GetColumns(p.DB.ctx, p.DB.Types); err != nil {
			logs.ErrorLog(err, "during reread table columns")
		}
	}

	return true
}

func (p *ParserCfgDDL) writeColumns(sql string) {

	for p.runDDL(sql); p.err != nil; p.runDDL(sql) {
		if pgErr, ok := p.err.(*pgconn.PgError); ok {
			if pgErr.Message == ErrCannotAlterColumnUsedView {
				if r := regErrView.FindStringSubmatch(pgErr.Detail); len(r) > 0 {
					sql = "drop " + r[1] + " view " + r[2] + "  CASCADE ;" + sql
				}
			} else if pgErr.Detail > "" {
				logs.StatusLog(sql, pgErr.Detail)
				if r := regErrNullValues.FindStringSubmatch(pgErr.Detail); len(r) > 0 {
					logs.StatusLog(r)
					//	todo: convert r to alter column
				}
				break
			} else {
				//logs.ErrorLog(err)
				break
			}

		} else {
			break
		}
	}
}

func (p *ParserCfgDDL) writeNotNullColumns(newNotNulls []string) {
	p.updDLL.WriteString(";\nUPDATE " + p.Name() + " SET " + strings.Join(newNotNulls, "=DEFAULT, ") + "=DEFAULT;\n")
	for j, col := range newNotNulls {
		if j == 0 {
			p.updDLL.WriteString("ALTER TABLE " + p.Name())
		} else {
			p.updDLL.WriteRune(',')
		}
		p.updDLL.WriteString(fmt.Sprintf(tplAlterNotNull, col))
	}
}

func (p *ParserCfgDDL) chkColumns(columns []ddlColumnDef) (newNotNulls []string, sqlDefaults *strings.Builder) {
	newNotNulls = make([]string, 0)
	sqlDefaults = &strings.Builder{}

	for i, column := range columns {
		p.line++
		sAlter, colName, colDefine := column.Full, column.Name, column.Define
		if colDefine == "" {
			logWarning("COLUMN", p.filename, colName+" has't type definition", i+1)
			continue
		}

		defaults := ""
		if newDef := RegDefault.FindStringSubmatch(colDefine); len(newDef) > 0 {
			defaults = newDef[1]
		}
		if strings.HasPrefix(colName, `"`) {
			colName = strings.Trim(colName, `"`)
		} else {
			colName = strings.ToLower(colName)
		}

		if col := p.FindColumn(colName); col == nil {
			if regNotNull.MatchString(sAlter) {
				if defaults > "" {
					newNotNulls = append(newNotNulls, colName)
				} else {
					logWarning("COLUMN", p.filename, colName+" has't default will be add without flag SET NULL", i+1)
				}
			}
			p.addColumn(sAlter)

		} else if flags := col.CheckAttr(colDefine); col.Primary() {
			p.checkPrimary(col, colDefine, flags)
		} else {
			p.checkColumn(col, colDefine, flags, defaults, sqlDefaults)
		}
	}
	return
}

func (p *ParserCfgDDL) chkAlterBuilder() {
	if p.updDLL == nil {
		p.updDLL = &strings.Builder{}
		p.updDLL.WriteString("ALTER TABLE " + p.Name() + " ")
	} else {
		p.updDLL.WriteRune(',')
	}
}

func (p *ParserCfgDDL) addColumn(sAlter string) {
	sAlter = regNotNull.ReplaceAllString(sAlter, "")

	p.chkAlterBuilder()
	p.updDLL.WriteString(" ADD COLUMN " + sAlter)
}

func (p *ParserCfgDDL) checkPrimary(col Column, colDefine string, flags []FlagColumn) {
	if slices.Contains(flags, ChgType) {
		p.chkAlterBuilder()
		_, _ = fmt.Fprintf(p.updDLL, tplAlterColumnType, col.Name(), colDefine)
		return
	}
}

func (p *ParserCfgDDL) checkColumn(col Column, colDefine string, flags []FlagColumn, defaults string, sqlDefaults *strings.Builder) {

	if len(flags) == 0 {
		return
	}

	typeDef := getNewTypeDef(col, colDefine)

	colName := col.Name()
	if strings.IndexRune(colName, ' ') > 0 && !(strings.HasPrefix(colName, `"`) && strings.HasSuffix(colName, `"`)) {
		colName = `"` + colName + `"`
	}

	usingArray := ""
	if slices.Contains(flags, ChgToArray) {
		var ok bool
		usingArray, ok = usingArrayConversion(col, colName, typeDef)
		if !ok {
			logs.ErrorLog(ErrArrayToScalar, "table %s column %s: %s -> %s", p.Name(), colName, col.Type(), typeDef)
			return
		}
	}

	p.chkAlterBuilder()

	comma := ' '
	for _, token := range flags {
		p.updDLL.WriteRune(comma)
		switch token {
		// change length
		case ChgLength:
			_, _ = fmt.Fprintf(p.updDLL, tplAlterColumnType, colName, typeDef)

		// change defaults
		case ChgDefault:
			_, _ = fmt.Fprintf(p.updDLL, tplAlterSetDefault, colName, defaults)

		// change type
		case ChgType:
			if col.BasicTypeInfo() == types.IsString && isDigTYpe(typeDef) {
				_, _ = fmt.Fprintf(p.updDLL,
					" ALTER COLUMN %s DROP default, ALTER COLUMN %[1]s TYPE %s using (CASE WHEN Trim(%[1]s)='' THEN 0 ELSE %[1]s::%s END)",
					colName, typeDef)
			} else {
				_, _ = fmt.Fprintf(p.updDLL, " ALTER COLUMN %s DROP default, ALTER COLUMN %[1]s TYPE %s using %[1]s::%s", colName, typeDef)
			}
			p.restoreDefault(colName, defaults, flags)

		// change type to Array
		case ChgToArray:
			_, _ = fmt.Fprintf(p.updDLL, " ALTER COLUMN %s DROP default, ALTER COLUMN %[1]s TYPE %s USING %s",
				colName,
				typeDef,
				usingArray,
			)
			p.restoreDefault(colName, defaults, flags)

		// set not nullable
		case MustNotNull:
			if defaults == "" || col.Default() != nil {
				_, _ = fmt.Fprintf(p.updDLL, tplAlterNotNull, colName)
			} else {
				_, _ = fmt.Fprintf(sqlDefaults, `;
UPDATE %s SET %s=DEFAULT
WHERE %[2]s is null;
ALTER TABLE %[1]s `+tplAlterNotNull, p.Name(), colName)
				continue
			}
		// set nullable
		case Nullable:
			_, _ = fmt.Fprintf(p.updDLL, "ALTER COLUMN %s DROP not null", colName)

		default:
			logs.StatusLog("unknown column flag")
			continue
		}

		comma = ','
	}
}

func getNewTypeDef(col Column, colDefine string) string {
	attr := strings.Split(colDefine, " ")
	typeDef := attr[0]
	colType := col.Type()
	switch typeDef {
	case "serial":
		typeDef = "integer"
	case "bigserial":
		typeDef = "bigint"
	case "money":
		if colType == "double precision" {
			typeDef = "numeric::" + typeDef
		}
	case "character":
		if strings.HasPrefix(attr[1], "varying") ||
			(strings.Contains(typeDef, "(") && !strings.Contains(typeDef, ")")) {
			typeDef += " " + attr[1]
		}
	case "double":
		if colType == "money" {
			typeDef = "numeric::" + typeDef
		}
		typeDef += " " + attr[1]
	}
	return typeDef
}

func (p *ParserCfgDDL) addComment(ddl string) bool {
	if res := regCommentTable.FindAllStringSubmatch(ddl, -1); len(res) > 0 {
		tokens := res[0]
		if tokens[1] != p.Table.Name() {
			logs.StatusLog(ddl)
			logError(errors.Errorf(errWrongTableName.Error(), tokens[1], "comment table"), ddl, p.filename)
			return true
		}
		if tokens[2] == p.Table.Comment() {
			return true
		}

		p.runDDL(ddl)
		return true

	} else if res := regCommentColumn.FindAllStringSubmatch(ddl, -1); len(res) > 0 {
		tokens := res[0]
		if tokens[1] != p.Table.Name() {
			logError(errors.Errorf(errWrongTableName.Error(), tokens[1], "comment column"), ddl, p.filename)
			return true
		}
		colName := strings.ToLower(tokens[2])
		if strings.HasPrefix(colName, `"`) {
			colName = strings.Trim(tokens[2], `"`)
		}
		col := p.FindColumn(colName)
		if col == nil {
			logError(&ErrUnknownSql{Line: p.line, Msg: "not found column " + colName}, ddl, p.filename)
			return true
		}

		if col.Comment() != strings.ReplaceAll(tokens[3], "''", "'") {
			p.runDDL(ddl)
		}
		return true
	}

	return false
}

func (p *ParserCfgDDL) skipPartition(ddl string) bool {
	fields := regPartitionTable.FindStringSubmatch(strings.ToLower(ddl))
	if len(fields) == 0 {
		return false
	}

	_, ok := p.DB.Tables[fields[1]]
	if !ok {
		p.runDDL(ddl)
	}

	return true
}

func (p *ParserCfgDDL) updateIndex(ddl string) bool {
	ind, err := p.checkDDLCreateIndex(ddl)
	if err != nil {
		p.err = err
		return true
	}

	if ind == nil {
		return false
	}

	if oldInd := p.FindIndex(ind.Name); oldInd == nil {
		// create new index
		p.runDDL(ddl)
	} else {
		columns := oldInd.Columns
		hasChanges := !(len(columns) == len(ind.Columns))
		if hasChanges {
			logInfo(preDB_CONFIG, p.filename,
				fmt.Sprintf("index '%s' exists! New columns '%v'", oldInd.Name, ind.Columns),
				p.line)
			logs.DebugLog(oldInd, ind)
		}
		for _, name := range ind.Columns {

			hasChanges = !slices.Contains(columns, name)
			if !hasChanges {
				continue
			}

			logInfo(preDB_CONFIG, p.filename,
				fmt.Sprintf("index '%s' exists! New column '%s'", oldInd.Name, name),
				p.line)
		}

		if oldInd.Expr != ind.Expr {
			if strings.Replace(oldInd.Expr, ")", "", -1) == strings.Replace(ind.Expr, ")", "", -1) {
				logWarning(alreadyExists, p.filename,
					fmt.Sprintf("index '%s' expr has diff: '%s' <-> '%s' but this is some index expression", ind.Name, ind.Expr, oldInd.Expr),
					p.line)
			} else {
				logInfo(preDB_CONFIG, p.filename,
					fmt.Sprintf("index '%s' has new expr '%s' (old ='%s')", ind.Name, ind.Expr, oldInd.Expr),
					p.line)
				hasChanges = true
			}
		}

		if ind.foreignTable > "" && ind.deleteCascade == "set null" {
			logInfo(preDB_CONFIG, p.filename,
				fmt.Sprintf("reference to '%s' exists! Update  '%s' delete '%s'", ind.foreignTable,
					ind.updateCascade, ind.deleteCascade),
				p.line)
		}

		if oldInd.Unique != ind.Unique {
			logInfo(preDB_CONFIG, p.filename,
				fmt.Sprintf("New unique condition '%v' exists! Old  '%v'", ind.Unique, oldInd.Unique),
				p.line)
			hasChanges = true
		}
		//}

		if hasChanges {
			logs.StatusLog(ind)
			if ind.foreignColumn > "" {
				p.runDDL("DROP CONSTRAINT " + oldInd.Name)
			} else {
				p.runDDL("DROP INDEX " + oldInd.Name)
			}
			p.runDDL(ddl)
		}
	}

	return true
}

func (p *ParserCfgDDL) alterColumn(colName string, sAlter ...string) error {
	ddl := fmt.Sprintf(`ALTER TABLE %s %s`, p.Name(), strings.Join(sAlter, ","))

	switch p.runDDL(ddl); {
	case p.err == nil:
		logInfo(preDB_CONFIG, p.filename, ddl, p.line)
		p.ReReadColumn(p.DB.ctx, colName)

	case IsErrorForReplace(p.err):
		logs.ErrorLog(p.err, `Field %s.%s, different with define: '%s' %v`, p.Name(), ddl)

	case IsErrorNullValues(p.err):
		defaults := RegDefault.FindStringSubmatch(strings.ToLower(ddl))
		if len(defaults) > 1 && defaults[1] > "" {
			p.runDDL(fmt.Sprintf(`UPDATE %s SET %s=$1`, p.Name(), colName), defaults[1])
		}

	default:
	}

	return p.err
}

func (p *ParserCfgDDL) alterTable(ddl string) bool {
	if !strings.HasPrefix(strings.ToLower(ddl), "alter table") {
		return false
	}

	p.runDDL(ddl)

	return true
}

// restoreDefault sets the default back after a type change dropped it,
// unless the default is changed anyway by the ChgDefault flag.
func (p *ParserCfgDDL) restoreDefault(colName, defaults string, flags []FlagColumn) {
	if defaults > "" && !slices.Contains(flags, ChgDefault) {
		_, _ = fmt.Fprintf(p.updDLL, ","+tplAlterSetDefault, colName, defaults)
	}
}

func isDigTYpe(def string) bool {
	return strings.HasPrefix(strings.ToLower(def), "double") ||
		strings.HasPrefix(strings.ToLower(def), "float") ||
		strings.HasPrefix(strings.ToLower(def), "int") ||
		strings.HasPrefix(strings.ToLower(def), "numeric")
}

// usingArrayConversion returns USING-expression for changing column between array & scalar types.
// Array -> scalar is allowed only for json/jsonb (whole array is kept as JSON array),
// all other conversions may lose data, so they return ok=false.
func usingArrayConversion(col Column, colName, typeDef string) (using string, ok bool) {
	if c, isArr := col.(interface{ IsArray() bool }); isArr && c.IsArray() && !strings.HasSuffix(typeDef, "[]") {
		switch strings.ToLower(typeDef) {
		case "jsonb":
			return fmt.Sprintf("to_jsonb(%s)", colName), true
		case "json":
			return fmt.Sprintf("to_json(%s)", colName), true
		default:
			return "", false
		}
	}

	// scalar -> array
	return fmt.Sprintf("array[%[1]s::%[2]s]::%[3]s", colName, strings.TrimSuffix(typeDef, "[]"), typeDef), true
}
