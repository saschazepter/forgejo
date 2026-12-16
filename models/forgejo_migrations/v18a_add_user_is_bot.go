// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package forgejo_migrations

import (
	"forgejo.org/models/db"

	"code.forgejo.org/xorm/xorm"
	"xorm.io/builder"
)

func init() {
	registerMigration(&Migration{
		Description: "add is_bot column to user table and migrate from type = UserTypeBot to type = UserTypeIndividual and is_bot = true",
		Upgrade:     addUserIsBot,
	})
}

func addUserIsBot(x *xorm.Engine) error {
	type UserType int
	const (
		UserTypeIndividual UserType = 0
		UserTypeBot        UserType = 4
	)
	type User struct {
		ID    int64 `xorm:"pk autoincr"`
		Type  UserType
		IsBot bool `xorm:"NOT NULL DEFAULT false"`
	}

	_, err := x.SyncWithOptions(xorm.SyncOptions{IgnoreDropIndices: true}, new(User))
	if err != nil {
		return err
	}

	_, err = db.GetEngine(db.DefaultContext).Where(builder.Eq{
		"type": UserTypeBot,
	}).Cols("is_bot", "type").Update(&User{IsBot: true, Type: UserTypeIndividual})

	return err
}
