// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package issues

import (
	"context"
	"strconv"
	"testing"
	"time"

	"forgejo.org/models/unittest"
	"forgejo.org/modules/indexer/issues/internal"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type lockCheckingIndexer struct {
	internal.Indexer
	check func(operation string, ids ...int64)
}

func (i *lockCheckingIndexer) Index(_ context.Context, issues ...*internal.IndexerData) error {
	for _, issue := range issues {
		i.check("index", issue.ID)
	}
	return nil
}

func (i *lockCheckingIndexer) Delete(_ context.Context, ids ...int64) error {
	i.check("delete", ids...)
	return nil
}

func TestIssueIndexerQueueHandlerLocks(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	// Check whether `id` can be locked; released immediately.
	canLock := func(id int64) bool {
		ok, unlock := issueIndexerLocks.TryLock(strconv.FormatInt(id, 10))
		unlock()
		return ok
	}

	var writes []string
	var indexer internal.Indexer = &lockCheckingIndexer{
		check: func(operation string, ids ...int64) {
			writes = append(writes, operation)
			if operation == "index" {
				assert.Equal(t, []int64{1}, ids)
			} else {
				// The handler acquires locks in the order passed to Delete.
				assert.Equal(t, []int64{1, 2}, ids)
			}
			for _, id := range ids {
				assert.False(t, canLock(id), "issue %d unlocked during write", id)
			}
			assert.True(t, canLock(3), "unrelated issue locked during write")
		},
	}
	defer globalIndexer.Store(globalIndexer.Swap(&indexer))

	handle := getIssueIndexerQueueHandler(t.Context())
	require.Empty(t, handle(&IndexerMetadata{ID: 1}))
	require.True(t, canLock(1), "update leaked lock")

	// Check bulk locking has deadlock protections (ordering, deduplication):
	for _, ids := range [][]int64{
		{1, 2},
		{2, 1}, // lockCheckingIndexer.check will verify that the order {1, 2} comes comes to delete
		{2, 1, 2},
	} {
		item := &IndexerMetadata{IsDelete: true, IDs: ids}
		done := make(chan []*IndexerMetadata, 1)
		go func() {
			done <- handle(item)
		}()
		select {
		case unhandled := <-done:
			require.Empty(t, unhandled)
		case <-time.After(30 * time.Second):
			t.Fatal("possible deadlock acquiring issue locks for bulk deletion")
		}
		require.True(t, canLock(1), "delete leaked lock")
		require.True(t, canLock(2), "delete leaked lock")
	}
	assert.Equal(t, []string{"index", "delete", "delete", "delete"}, writes)
}
