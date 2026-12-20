// Copyright 2026 The Forgejo Authors.
// SPDX-License-Identifier: GPL-3.0-or-later

package locking

import (
	"cmp"
	"slices"
	"strings"

	"forgejo.org/modules/container"
	"forgejo.org/modules/sync"
)

// repoWorkingPool locks concurrent identity updates to repositories.  As a RWMutex, Lock (writer/exclusive locks) are
// used on entire owners of repositores when the owner is being changed, and RLock (reader locks) are used on the owner
// of repositories when a repository within the owner is being changed; this allows multiple concurrent modifications
// within one owner, as long as the owner isn't being changed.  Lock (writer/exclusive) locks are also used on specific
// repositories.
var repoWorkingPool = sync.RWMutexMap{}

type RepoName struct {
	OwnerName      string
	RepositoryName string
}

func (n RepoName) String() string {
	// Lowernaming here matches user_model.UserPath & repo.RepoPath, but can't import due to import cycles.
	return strings.ToLower(n.OwnerName) + "\x00" + strings.ToLower(n.RepositoryName)
}

// Perform an in-memory lock on a set of repository names, ensuring that the current goroutine has exclusive access to
// these names.  LockRepositoryNames must be used whenever a repository's identity is being modified (create, rename,
// transfer, delete).
func LockRepositoryNames(names ...RepoName) func() {
	// To avoid deadlocks where two concurrent ops try to lock repository names in different orders and block each
	// other, always sort repository names.
	slices.SortFunc(names, func(n1, n2 RepoName) int {
		// Owner names must come first so that we match the order in LockOwnerNames.
		if c := cmp.Compare(strings.ToLower(n1.OwnerName), strings.ToLower(n2.OwnerName)); c != 0 {
			return c
		}
		return cmp.Compare(strings.ToLower(n1.RepositoryName), strings.ToLower(n2.RepositoryName))
	})

	unlocks := make([]func(), 0, len(names)+1)

	// RLock the owner names, preventing any owner-level identity changes (owner delete, create, rename) from occurring,
	// but allowing other repository identity changes within this owner.  Deduplicate as we lock so that we don't
	// deadlock ourselves if the caller provided the same owner name twice.
	ownerNames := container.SetOf[string]()
	for _, n := range names {
		ownerName := strings.ToLower(n.OwnerName) // matches user_model.UserPath
		if !ownerNames.Contains(ownerName) {
			unlocks = append(unlocks, repoWorkingPool.RLock(ownerName))
			ownerNames.Add(ownerName)
		}
	}

	// Lock the repository names.  Deduplicate as we lock so that we don't deadlock ourselves if the caller provided the
	// same owner name twice.
	repoNames := container.SetOf[string]()
	for _, n := range names {
		repoName := n.String()
		if !repoNames.Contains(repoName) {
			unlocks = append(unlocks, repoWorkingPool.Lock(n.String()))
			repoNames.Add(repoName)
		}
	}

	return func() {
		for _, f := range slices.Backward(unlocks) {
			f()
		}
	}
}

// Perform an in-memory lock on a set of owners names, ensuring that the current goroutine has exclusive access to these
// names.  LockOwnerNames must be used whenever a user's identity is being modified (create, rename, delete) to ensure
// no concurrent repository identity modifications are occurring.
func LockOwnerNames(names ...string) func() {
	// To avoid deadlocks where two concurrent ops try to lock owner names in different orders and block each other,
	// always sort owner names.
	slices.SortFunc(names, func(n1, n2 string) int {
		return cmp.Compare(strings.ToLower(n1), strings.ToLower(n2)) // matches user_model.UserPath
	})

	unlocks := make([]func(), 0, len(names))

	// LockRepositoryNames performs RLock on the owners, here we perform Lock.  This exclusively locks the entire owner
	// namespace.  Deduplicate as we lock so that we don't deadlock ourselves if the caller provided the same owner name
	// twice.
	ownerNames := container.SetOf[string]()
	for _, n := range names {
		ownerName := strings.ToLower(n) // matches user_model.UserPath
		if !ownerNames.Contains(ownerName) {
			unlocks = append(unlocks, repoWorkingPool.Lock(ownerName))
			ownerNames.Add(ownerName)
		}
	}

	return func() {
		for _, f := range slices.Backward(unlocks) {
			f()
		}
	}
}
