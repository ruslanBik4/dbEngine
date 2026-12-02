// Copyright 2020 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package psql

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/tracelog"
	"github.com/pkg/errors"
	"golang.org/x/xerrors"

	"github.com/ruslanBik4/gotools"
	"github.com/ruslanBik4/logs"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

type pgxLog struct {
	pool *Conn
}

func (l *pgxLog) Log(ctx context.Context, ll tracelog.LogLevel, msg string, data map[string]any) {

	switch ll {
	case tracelog.LogLevelTrace, tracelog.LogLevelDebug:
		logs.DebugLog("[[PGX]] %s %+v", msg, data)

	case tracelog.LogLevelInfo:
		logs.StatusLog("[[PGX]] %s %+v", msg, data)

	case tracelog.LogLevelWarn, tracelog.LogLevelError:
		l.chkError(msg, data)

	case tracelog.LogLevelNone:
		if ch, ok := ctx.Value("debugChan").(chan any); ok {
			ch <- data
		}

	default:
		logs.ErrorLog(errors.New("invalid level "), ll.String())
	}
}

func (l *pgxLog) chkError(msg string, data map[string]any) {
	sql, hasSQL := data["sql"].(string)
	if hasSQL {
		sql = gotools.StartEndString(sql, 200)
		logs.CustomLog(logs.DEBUG, "[PGX]", "sgl", 0, sql, logs.FgErr)
	}

	l.chkErrorType(msg, data, data["err"], sql)

}

func (l *pgxLog) chkErrorType(msg string, data map[string]any, err any, sql string) {
	// a deadline or a cancel of the caller (no free connection in time, a closed
	// request) is not an error of the database: the caller gets it and decides
	if e, ok := err.(error); ok && (errors.Is(e, context.DeadlineExceeded) || errors.Is(e, context.Canceled)) {
		logs.DebugLog("[PGX] %s: %v after %v, pool: %s", msg, e, data["time"], l.pool.GetStat())
		return
	}

	switch err := err.(type) {
	case nil:
		logs.DebugLog(msg, data)

	case *pgconn.PgError:
		l.printPgError(msg, data, sql, err)

	case *pgx.ScanArgError:
		field := err.FieldName
		if field == "" {
			field = fmt.Sprintf("#%d", err.ColumnIndex)
		}
		logs.ErrorLog(err.Err, "ScanArgError: field '%s', args: %v", field, data["args"])

	case pgx.ScanArgError:
		field := err.FieldName
		if field == "" {
			field = fmt.Sprintf("#%d", err.ColumnIndex)
		}
		logs.ErrorLog(err.Err, "ScanArgError: field '%s', args: %v", field, data["args"])

	case *pgconn.ConnectError:
		var t int
		duration, ok := data["time"].(time.Duration)
		if ok {
			t = (int)(duration)
		}
		logs.CustomLog(logs.ERROR, "[PGX]", msg+".time", t, err.Error(), logs.FgErr)

	case pgx.ErrPreprocessingBatch:
		logs.ErrorLog(err, "Error preprocessing batch: %s", err.SQL())

	case xerrors.Wrapper:
		l.printError(err.Unwrap(), msg, data)

	case error:
		l.printError(err, msg, data)

	default:
		l.printError(fmt.Errorf("unknow error %#v", err), msg, data)
	}
}

func (l *pgxLog) printError(err error, msg string, data map[string]any) {
	if e, ok := err.(xerrors.Wrapper); ok {
		l.chkErrorType(msg, data, e.Unwrap(), "")
		return
	} else {
		logs.StatusLog("[PGX] %#v", err, data)
	}

	switch err {
	case pgx.ErrNoRows:
		logs.DebugLog("pgx: no rows in result set | %s", msg)

	case pgx.ErrTooManyRows:
		logs.ErrorLog(err, "Too many rows returned", data)

	case pgx.ErrTxClosed:
		logs.ErrorLog(err, "Transaction is closed: %s", msg)

	case pgx.ErrTxCommitRollback:
		logs.ErrorLog(err, "Transaction commit/rollback error: %s", msg)

	default:
		logs.ErrorLog(err, "Unhandled error:%s %[1]T %v", msg, data)
		logs.ErrorStack(err)
	}
}

func (l *pgxLog) printPgError(msg string, data map[string]any, sql string, err *pgconn.PgError) string {
	logPgError(msg, data["args"], sql, err)

	l.pool.addNotice(data["pid"].(uint32), (*pgconn.Notice)(err))
	return sql
}

func logPgError(msg string, args any, sql string, err *pgconn.PgError) {
	if dbEngine.IsErrorAlreadyExists(err) {
		submatch := dbEngine.RegAlreadyExists.FindStringSubmatch(err.Error())
		fileName := submatch[2] + ".ddl"
		logs.CustomLog(logs.WARNING, "ALREADY_EXISTS", fileName, int(err.Line), err.Message, logs.FgInfo)
	} else {
		logs.CustomLog(
			logs.ERROR,
			"PGX_ERROR",
			err.File, int(err.Line),
			fmt.Sprintf("%s: %s, '%s %s(%s)', args: %+v, %v",
				msg,
				err.Detail,
				gotools.StartEndString(sql, 125),
				gotools.StartEndString(err.Where, 100),
				err.Hint,
				args, err),
			logs.FgErr,
		)
	}
}

// SetLogLevel set logs level DB operations
func SetLogLevel(lvl string) tracelog.LogLevel {
	logLvl, err := tracelog.LogLevelFromString(lvl)
	if err == nil {
		return logLvl
	}

	switch lvl {
	case "WARNING":
		return tracelog.LogLevelWarn
	case "INFO":
		return tracelog.LogLevelInfo
	case "DEBUG":
		return tracelog.LogLevelDebug
	case "TRACE":
		return tracelog.LogLevelTrace
	default:
		return tracelog.LogLevelError
	}
}

var regWarning = regexp.MustCompile(`function\s+([^(\s]+)\([^)]+\)\s+line\s+(\d+)\s+at\s+(RAISE|CALL)`)

// PrintNotice logging some psql messages (invoked command 'RAISE ...')
func PrintNotice(c *pgconn.PgConn, n *pgconn.Notice) {
	level := logs.CRITICAL
	fgErr := logs.FgDebug
	msg := n.Message

	switch {
	case n.Code == "42P07" || strings.Contains(n.Message, "skipping"):
		level = logs.NOTICE
		msg = fmt.Sprintf("skip operation: %s", n.Message)

	case n.Severity == "INFO":
		level = logs.INFO
		fgErr = logs.FgInfo

	case n.Code > "00000":
		err := (*pgconn.PgError)(n)
		fgErr = logs.FgErr
		if n.Severity == "WARNING" {
			level = logs.WARNING
		}

		if regWarning.MatchString(n.Where) {
			for _, i := range regWarning.FindAllStringSubmatch(n.Where, -1) {
				n.File = i[1] + ".ddl"
				line, _ := strconv.Atoi(i[2])
				n.Line = int32(line)
			}
		} else {
			msg = fmt.Sprintf(
				"%v, hint: %s, where: %s, %s %s",
				err,
				n.Hint,
				gotools.StartEndString(n.Where, 100),
				err.SQLState(),
				err.Routine,
			)
		}

	case strings.HasPrefix(n.Message, "[[ERROR]]"):
		level = logs.ERROR
		fgErr = logs.FgErr
		msg = strings.TrimPrefix(n.Message, "[[ERROR]]") + n.Severity

	default: // DEBUG
		level = logs.DEBUG
		msg = fmt.Sprintf("%+v %s (PID:%d)", n.Severity, n.Message, c.PID())
	}

	logs.CustomLog(
		level,
		"DB_EXEC",
		n.File,
		int(n.Line),
		msg,
		fgErr,
	)
}
