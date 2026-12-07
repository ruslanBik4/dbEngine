// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sqldb

import (
	"go/types"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ruslanBik4/gotools/typesExt"
)

func TestNormalize(t *testing.T) {
	assert.Equal(t, "abc", normalize([]byte("abc"), types.String))
	assert.Equal(t, 49.9, normalize([]byte("49.90"), types.Float64))
	assert.Equal(t, int64(-7), normalize([]byte("-7"), types.Int32))
	assert.Equal(t, uint64(7), normalize([]byte("7"), types.Uint64))
	assert.Equal(t, []byte{1, 2}, normalize([]byte{1, 2}, types.UnsafePointer))
	assert.Equal(t, "2026-01-02", normalize([]byte("2026-01-02"), typesExt.TStruct))
	assert.Equal(t, int64(5), normalize(int64(5), types.Int64))
	assert.Nil(t, normalize(nil, types.String))
}

func TestColumn_BasicTypeInfo(t *testing.T) {
	assert.Equal(t, types.BasicInfo(0), (&Column{kind: typesExt.TStruct}).BasicTypeInfo())
	assert.Equal(t, types.IsInteger, (&Column{kind: types.Int64}).BasicTypeInfo())
}
