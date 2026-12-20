// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package sync

import (
	"sync"
)

// RWMutexMap is basically a map[string]sync.RWMutex which allows you to have one RWMutex per string key being locked.
// Unlike a map[string]sync.RWMutex, this map will automatically remove the RWMutexes from itself when they are not
// being waited for, preventing resource waste. It does this by keeping a reference count of the current Lock calls for
// the given key.
//
// Compared to [MutexMap], RWMutexMap uses more memory per mutex, but adds the RLock capability for both shared and
// exclusive access to a key.
type RWMutexMap struct {
	mu       sync.Mutex // mutex to be held when accessing mutexMap
	mutexMap map[string]*refcountRWMutex
}

type refcountRWMutex struct {
	refCount int // access to refCount is protected by the RWMutexMap's mu
	sync.RWMutex
}

// Locks the given key, and returns a function that must be invoked to unlock the key and cleanup the mutex.
func (m *RWMutexMap) Lock(key string) func() {
	mutex := m.getOrCreateMutex(key)
	mutex.Lock()
	return m.makeUnlock(mutex, key, false)
}

// Read-locks the given key, and returns a function that must be invoked to unlock the key and cleanup the mutex.
// Implemented with RWMutex.RLock.  Other concurrent operations can RLock the same key, but no concurrent operation can
// Lock a key while it RLock'd, and no concurrent operation can RLock a key while it is Locked.
func (m *RWMutexMap) RLock(key string) func() {
	mutex := m.getOrCreateMutex(key)
	mutex.RLock()
	return m.makeUnlock(mutex, key, true)
}

// Attempts to lock the given key, and returns whether the key was locked, and a function that must be invoked to unlock
// the key and cleanup the mutex.  The returned function must be invoked even if the lock acqusition result was false.
func (m *RWMutexMap) TryLock(key string) (bool, func()) {
	mutex := m.getOrCreateMutex(key)
	lockAcquired := mutex.TryLock()
	if !lockAcquired {
		return false, func() {
			m.releaseMutex(mutex, key)
		}
	}
	return true, m.makeUnlock(mutex, key, false)
}

func (m *RWMutexMap) getOrCreateMutex(key string) *refcountRWMutex {
	m.mu.Lock()
	if m.mutexMap == nil {
		m.mutexMap = make(map[string]*refcountRWMutex)
	}
	mutex, ok := m.mutexMap[key]
	if !ok {
		mutex = &refcountRWMutex{}
		m.mutexMap[key] = mutex
	}
	mutex.refCount++
	m.mu.Unlock()

	return mutex
}

func (m *RWMutexMap) makeUnlock(mutex *refcountRWMutex, key string, rlock bool) func() {
	unlockPending := true

	return func() {
		if !unlockPending {
			// unlocking twice would cause incorrect reference counts and might release another goroutine's mutex -- try
			// to detect and panic so that this programming error can be found closest to the source.
			panic("RWMutexMap unlock invoked twice")
		}
		unlockPending = false
		if rlock {
			mutex.RUnlock()
		} else {
			mutex.Unlock()
		}

		m.releaseMutex(mutex, key)
	}
}

func (m *RWMutexMap) releaseMutex(mutex *refcountRWMutex, key string) {
	m.mu.Lock()
	mutex.refCount--
	if mutex.refCount == 0 {
		delete(m.mutexMap, key)
	}
	m.mu.Unlock()
}
