// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package schema

import (
	"context"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

type pgKey struct{ primary, generated bool }

// postgresKeys reads primary key columns and serial/identity columns of the current schema.
func postgresKeys(ctx context.Context, conn dbEngine.Connection) (map[string]pgKey, error) {
	keys := make(map[string]pgKey)
	err := conn.SelectAndRunEach(ctx, func(values []any, _ []dbEngine.Column) error {
		keys[values[0].(string)+"."+values[1].(string)] = pgKey{primary: values[2].(bool), generated: values[3].(bool)}
		return nil
	}, `SELECT c.table_name::text, c.column_name::text,
			EXISTS (SELECT 1 FROM information_schema.table_constraints tc
				JOIN information_schema.key_column_usage k
					ON k.constraint_schema = tc.constraint_schema AND k.constraint_name = tc.constraint_name
				WHERE tc.constraint_type = 'PRIMARY KEY' AND tc.table_schema = c.table_schema
					AND tc.table_name = c.table_name AND k.column_name = c.column_name),
			coalesce(c.column_default LIKE 'nextval(%', false) OR c.is_identity = 'YES'
		FROM information_schema.columns c
		WHERE c.table_schema = current_schema()`)

	return keys, err
}
