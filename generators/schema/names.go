// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package schema

import (
	"strings"
	"unicode"

	"github.com/iancoleman/strcase"
)

// Pascal returns PascalCase of a database name: "user_id" -> "UserId".
func Pascal(name string) string { return safeStart(strcase.ToCamel(name)) }

// Camel returns camelCase of a database name: "user_id" -> "userId".
func Camel(name string) string { return safeStart(strcase.ToLowerCamel(name)) }

// Snake returns snake_case of a database name.
func Snake(name string) string { return safeStart(strcase.ToSnake(name)) }

func safeStart(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			return r
		}
		return '_'
	}, s)
	if s == "" || unicode.IsDigit(rune(s[0])) {
		return "f_" + s
	}

	return s
}

// Safe returns name, or name with suffix when it is one of keywords.
func Safe(name string, keywords map[string]bool, suffix string) string {
	if keywords[name] {
		return name + suffix
	}

	return name
}
