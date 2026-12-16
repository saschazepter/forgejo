// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package forgejo_migrations

import (
	"testing"

	"forgejo.org/models/db"
	migration_tests "forgejo.org/models/gitea_migrations/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_addUserIsBot(t *testing.T) {
	type UserType int
	type User struct {
		ID    int64 `xorm:"pk autoincr"`
		Type  UserType
		IsBot bool `xorm:"NOT NULL DEFAULT false"`
	}
	x, deferable := migration_tests.PrepareTestEnv(t, 0, new(User))
	defer deferable()
	if x == nil || t.Failed() {
		return
	}

	require.NoError(t, addUserIsBot(x))

	var users []User
	require.NoError(t, db.GetEngine(t.Context()).OrderBy("id ASC").Find(&users))
	assert.Equal(t, []User{
		{
			ID:    1,
			Type:  0,
			IsBot: false,
		},
		{
			ID:    2,
			Type:  0,
			IsBot: true,
		},
		{
			ID:    3,
			Type:  1,
			IsBot: false,
		},
	}, users)
}
