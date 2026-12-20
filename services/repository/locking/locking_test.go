// Copyright 2026 The Forgejo Authors.
// SPDX-License-Identifier: GPL-3.0-or-later

package locking

import (
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLockRepositoryNames(t *testing.T) {
	t.Run("Different Keys", func(t *testing.T) {
		unlock1 := LockRepositoryNames(RepoName{OwnerName: "user1", RepositoryName: "repo1"})
		unlock2 := LockRepositoryNames(RepoName{OwnerName: "user1", RepositoryName: "repo2"})
		unlock3 := LockRepositoryNames(RepoName{OwnerName: "user2", RepositoryName: "repo1"})
		unlock4 := LockRepositoryNames(RepoName{OwnerName: "user2", RepositoryName: "repo2"})
		unlock1()
		unlock2()
		unlock3()
		unlock4()
	})

	t.Run("Invalid Repo Name", func(t *testing.T) {
		// Locking can occur on an invalid name.  "." can collapse if filepath.Join() is used, causing a self-deadlock.
		unlock1 := LockRepositoryNames(RepoName{OwnerName: "user1", RepositoryName: "."})
		unlock1()
	})

	t.Run("Duplication Safe", func(t *testing.T) {
		unlock := LockRepositoryNames(
			RepoName{OwnerName: "user1", RepositoryName: "repo1"},
			RepoName{OwnerName: "user1", RepositoryName: "repo1"},
			RepoName{OwnerName: "user1", RepositoryName: "repo1"},
		)
		unlock()
	})

	t.Run("Concurrent Same Key", func(t *testing.T) {
		var anotherLockActive atomic.Bool
		var firstError atomic.Value
		var wg sync.WaitGroup

		for range 20 {
			wg.Go(func() {
				unlock := LockRepositoryNames(RepoName{OwnerName: "user1", RepositoryName: "repo1"})
				defer unlock()

				// should *not* find that another goroutine has put `true` into here.
				swapped := anotherLockActive.CompareAndSwap(false, true)
				if !swapped {
					firstError.CompareAndSwap(nil, "anotherLockActive was true!")
				}
				time.Sleep(time.Duration(rand.Intn(20)) * time.Millisecond) // jitter the goroutines to ensure no serial execution
				anotherLockActive.Store(false)
			})
		}

		wg.Wait()

		if err := firstError.Load(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Deadlock Safe", func(t *testing.T) {
		var anotherLockActive atomic.Bool
		var firstError atomic.Value
		var wg sync.WaitGroup

		makeLock := func(rn ...RepoName) {
			unlock := LockRepositoryNames(rn...)
			defer unlock()

			// should *not* find that another goroutine has put `true` into here.
			swapped := anotherLockActive.CompareAndSwap(false, true)
			if !swapped {
				firstError.CompareAndSwap(nil, "anotherLockActive was true!")
			}
			time.Sleep(time.Duration(rand.Intn(20)) * time.Millisecond) // jitter the goroutines to ensure no serial execution
			anotherLockActive.Store(false)
		}

		for range 10 {
			wg.Go(func() {
				makeLock(
					RepoName{OwnerName: "user1", RepositoryName: "repo1"},
					RepoName{OwnerName: "user1", RepositoryName: "repo2"},
					RepoName{OwnerName: "user2", RepositoryName: "repo1"},
					RepoName{OwnerName: "user2", RepositoryName: "repo2"},
				)
			})
			wg.Go(func() {
				// Different order than the above could deadlock if not protected internally
				makeLock(
					RepoName{OwnerName: "user2", RepositoryName: "repo2"},
					RepoName{OwnerName: "user2", RepositoryName: "repo1"},
					RepoName{OwnerName: "user1", RepositoryName: "repo2"},
					RepoName{OwnerName: "user1", RepositoryName: "repo1"},
				)
			})
		}

		wg.Wait()

		if err := firstError.Load(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Case-insensitive Names", func(t *testing.T) {
		var anotherLockActive atomic.Bool
		var firstError atomic.Value
		var wg sync.WaitGroup

		makeLock := func(rn RepoName) {
			unlock := LockRepositoryNames(rn)
			defer unlock()

			// should *not* find that another goroutine has put `true` into here.
			swapped := anotherLockActive.CompareAndSwap(false, true)
			if !swapped {
				firstError.CompareAndSwap(nil, "anotherLockActive was true!")
			}
			time.Sleep(time.Duration(rand.Intn(20)) * time.Millisecond) // jitter the goroutines to ensure no serial execution
			anotherLockActive.Store(false)
		}

		for range 10 {
			wg.Go(func() {
				makeLock(RepoName{OwnerName: "user1", RepositoryName: "repo1"})
			})
			wg.Go(func() {
				makeLock(RepoName{OwnerName: "USER1", RepositoryName: "repo1"})
			})
			wg.Go(func() {
				makeLock(RepoName{OwnerName: "user1", RepositoryName: "REPO1"})
			})
		}

		wg.Wait()

		if err := firstError.Load(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestLockOwnerNames(t *testing.T) {
	t.Run("Different Keys", func(t *testing.T) {
		unlock1 := LockOwnerNames("user1")
		unlock2 := LockOwnerNames("user2")
		unlock1()
		unlock2()
	})

	t.Run("Duplication Safe", func(t *testing.T) {
		unlock := LockOwnerNames("user1", "user1", "user1")
		unlock()
	})

	t.Run("Concurrent Same Key", func(t *testing.T) {
		var anotherLockActive atomic.Bool
		var firstError atomic.Value
		var wg sync.WaitGroup

		for range 20 {
			wg.Go(func() {
				unlock := LockOwnerNames("user1")
				defer unlock()

				// should *not* find that another goroutine has put `true` into here.
				swapped := anotherLockActive.CompareAndSwap(false, true)
				if !swapped {
					firstError.CompareAndSwap(nil, "anotherLockActive was true!")
				}
				time.Sleep(time.Duration(rand.Intn(20)) * time.Millisecond) // jitter the goroutines to ensure no serial execution
				anotherLockActive.Store(false)
			})
		}

		wg.Wait()

		if err := firstError.Load(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Deadlock Safe", func(t *testing.T) {
		var anotherLockActive atomic.Bool
		var firstError atomic.Value
		var wg sync.WaitGroup

		makeLock := func(rn ...string) {
			unlock := LockOwnerNames(rn...)
			defer unlock()

			// should *not* find that another goroutine has put `true` into here.
			swapped := anotherLockActive.CompareAndSwap(false, true)
			if !swapped {
				firstError.CompareAndSwap(nil, "anotherLockActive was true!")
			}
			time.Sleep(time.Duration(rand.Intn(20)) * time.Millisecond) // jitter the goroutines to ensure no serial execution
			anotherLockActive.Store(false)
		}

		for range 10 {
			wg.Go(func() {
				makeLock("user1", "user2", "user3", "user4")
			})
			wg.Go(func() {
				// Different order than the above could deadlock if not protected internally
				makeLock("user3", "user1", "user2", "user4")
			})
		}

		wg.Wait()

		if err := firstError.Load(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Case-insensitive Owner Name", func(t *testing.T) {
		var anotherLockActive atomic.Bool
		var firstError atomic.Value
		var wg sync.WaitGroup

		makeLock := func(rn ...string) {
			unlock := LockOwnerNames(rn...)
			defer unlock()

			// should *not* find that another goroutine has put `true` into here.
			swapped := anotherLockActive.CompareAndSwap(false, true)
			if !swapped {
				firstError.CompareAndSwap(nil, "anotherLockActive was true!")
			}
			time.Sleep(time.Duration(rand.Intn(20)) * time.Millisecond) // jitter the goroutines to ensure no serial execution
			anotherLockActive.Store(false)
		}

		for range 10 {
			wg.Go(func() {
				makeLock("user1")
			})
			wg.Go(func() {
				makeLock("UsEr1")
			})
			wg.Go(func() {
				makeLock("USER1")
			})
		}

		wg.Wait()

		if err := firstError.Load(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Different LockRepositoryNames", func(t *testing.T) {
		unlock1 := LockOwnerNames("user1")
		unlock2 := LockRepositoryNames(RepoName{OwnerName: "user2", RepositoryName: "repo1"}) // different owner
		unlock1()
		unlock2()
	})

	t.Run("Concurrent Same LockRepositoryNames", func(t *testing.T) {
		var anotherLockActive atomic.Bool
		var firstError atomic.Value
		var wg sync.WaitGroup

		for range 10 {
			wg.Go(func() {
				unlock := LockOwnerNames("user1")
				defer unlock()

				// should *not* find that another goroutine has put `true` into here.
				swapped := anotherLockActive.CompareAndSwap(false, true)
				if !swapped {
					firstError.CompareAndSwap(nil, "anotherLockActive was true!")
				}
				time.Sleep(time.Duration(rand.Intn(20)) * time.Millisecond) // jitter the goroutines to ensure no serial execution
				anotherLockActive.Store(false)
			})
			wg.Go(func() {
				unlock := LockRepositoryNames(RepoName{OwnerName: "user1", RepositoryName: "repo1"})
				defer unlock()

				// should *not* find that another goroutine has put `true` into here.
				swapped := anotherLockActive.CompareAndSwap(false, true)
				if !swapped {
					firstError.CompareAndSwap(nil, "anotherLockActive was true!")
				}
				time.Sleep(time.Duration(rand.Intn(20)) * time.Millisecond) // jitter the goroutines to ensure no serial execution
				anotherLockActive.Store(false)
			})
		}

		wg.Wait()

		if err := firstError.Load(); err != nil {
			t.Fatal(err)
		}
	})
}
