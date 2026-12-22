// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package forgejo_migrations

import (
	"code.forgejo.org/xorm/xorm"
)

func init() {
	registerMigration(&Migration{
		Description: "remove from table repository field num_watches, add index on watch repo_id",
		Upgrade:     removeRepositoryNumWatchStatField,
	})
}

func removeRepositoryNumWatchStatField(x *xorm.Engine) error {
	_, err := x.Exec("ALTER TABLE `repository` DROP COLUMN num_watches")
	if err != nil {
		return err
	}

	// Add an index RepoID as it is now used for a cached count operation in `(repo *Repository) NumWatches(ctx context.Context)`
	type Watch struct {
		UserID int64 `xorm:"UNIQUE(watch)"`
		RepoID int64 `xorm:"UNIQUE(watch) INDEX"`
	}
	_, err = x.SyncWithOptions(xorm.SyncOptions{IgnoreDropIndices: true}, new(Watch))
	return err
}
