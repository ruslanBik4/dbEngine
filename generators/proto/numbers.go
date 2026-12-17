// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package proto

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// numbers of a row message read from an earlier generated file.
type numbers struct {
	Fields        map[string]int
	Reserved      []int
	ReservedNames []string
}

var (
	regField    = regexp.MustCompile(`^\s*(?:optional\s+|repeated\s+)?[A-Za-z_][\w.]*\s+([A-Za-z_]\w*)\s*=\s*(\d+)\s*[;\[]`)
	regReserved = regexp.MustCompile(`^\s*reserved\s+(.+);`)
	regRange    = regexp.MustCompile(`^(\d+)\s+to\s+(\d+|max)$`)
)

// readNumbers reads the field numbers of message from a .proto file; nil when
// the file does not exist.
func readNumbers(path, message string) (*numbers, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return parseNumbers(string(b), message)
}

func parseNumbers(text, message string) (*numbers, error) {
	res := &numbers{Fields: map[string]int{}}
	in, depth, found := false, 0, false
	for _, line := range strings.Split(text, "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		trimmed := strings.TrimSpace(line)
		if !in {
			if f := strings.Fields(trimmed); len(f) >= 2 && f[0] == "message" && strings.TrimSuffix(f[1], "{") == message {
				in, found, depth = true, true, strings.Count(line, "{")
			}
			continue
		}

		if depth == 1 {
			if m := regField.FindStringSubmatch(line); m != nil {
				n, _ := strconv.Atoi(m[2])
				res.Fields[m[1]] = n
			} else if m := regReserved.FindStringSubmatch(line); m != nil {
				if err := res.reserved(m[1]); err != nil {
					return nil, fmt.Errorf("proto: message %s: %w", message, err)
				}
			}
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if depth <= 0 {
			break
		}
	}
	if !found {
		return nil, nil
	}

	return res, nil
}

func (n *numbers) reserved(list string) error {
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		switch {
		case item == "":
		case strings.HasPrefix(item, `"`):
			n.ReservedNames = append(n.ReservedNames, strings.Trim(item, `"`))
		case regRange.MatchString(item):
			m := regRange.FindStringSubmatch(item)
			from, _ := strconv.Atoi(m[1])
			to := from
			if m[2] != "max" {
				to, _ = strconv.Atoi(m[2])
			}
			for i := from; i <= to && i-from < 10000; i++ {
				n.Reserved = append(n.Reserved, i)
			}
		default:
			v, err := strconv.Atoi(item)
			if err != nil {
				return fmt.Errorf("bad reserved %q", item)
			}
			n.Reserved = append(n.Reserved, v)
		}
	}

	return nil
}
