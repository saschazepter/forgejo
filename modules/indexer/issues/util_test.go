// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package issues

import (
	"testing"

	"forgejo.org/models/unittest"
	"forgejo.org/modules/indexer/issues/internal"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetIssueIndexerData(t *testing.T) {
	defer unittest.OverrideFixtures("modules/indexer/issues/TestGetIssueIndexerData")()
	require.NoError(t, unittest.PrepareTestDatabase())

	data, exists, err := getIssueIndexerData(t.Context(), 2)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t,
		&internal.IndexerData{
			ID:                 2,
			RepoID:             1,
			IsPublic:           true,
			Index:              2,
			Title:              "issue2",
			Content:            "content for the second issue",
			Comments:           []string{},
			IsPull:             true,
			IsClosed:           false,
			LabelIDs:           []int64{1, 4},
			NoLabel:            false,
			MilestoneID:        1,
			ProjectID:          1,
			ProjectColumnID:    0,
			PosterID:           1,
			AssigneeIDs:        []int64{0},
			MentionIDs:         []int64(nil),
			ReviewedIDs:        []int64{1},
			ReviewRequestedIDs: []int64{},
			SubscriberIDs:      []int64{},
			UpdatedUnix:        978307190,
			CreatedUnix:        946684810,
			DeadlineUnix:       0,
			CommentCount:       0,
		},
		data)

	data, exists, err = getIssueIndexerData(t.Context(), 100)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t,
		&internal.IndexerData{
			ID:                 100,
			RepoID:             40,
			IsPublic:           false, // public repo, but private owner
			Index:              1,
			Title:              "This is an issue on a public repo in a private org",
			Content:            "Yada yada yada.",
			Comments:           []string{},
			IsPull:             false,
			IsClosed:           false,
			LabelIDs:           []int64{},
			NoLabel:            true,
			MilestoneID:        0,
			ProjectID:          0,
			ProjectColumnID:    0,
			PosterID:           2,
			AssigneeIDs:        []int64{0},
			MentionIDs:         []int64(nil),
			ReviewedIDs:        []int64{},
			ReviewRequestedIDs: []int64{},
			SubscriberIDs:      []int64{},
			UpdatedUnix:        1764879458,
			CreatedUnix:        1764879458,
			DeadlineUnix:       0,
			CommentCount:       0,
		},
		data)

	data, exists, err = getIssueIndexerData(t.Context(), 101)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t,
		&internal.IndexerData{
			ID:                 101,
			RepoID:             39,
			IsPublic:           false, // public repo, but private owner
			Index:              1,
			Title:              "This is an issue on a public repo in a limited org",
			Content:            "Yada yada yada.",
			Comments:           []string{},
			IsPull:             false,
			IsClosed:           false,
			LabelIDs:           []int64{},
			NoLabel:            true,
			MilestoneID:        0,
			ProjectID:          0,
			ProjectColumnID:    0,
			PosterID:           2,
			AssigneeIDs:        []int64{0},
			MentionIDs:         []int64(nil),
			ReviewedIDs:        []int64{},
			ReviewRequestedIDs: []int64{},
			SubscriberIDs:      []int64{},
			UpdatedUnix:        1764879458,
			CreatedUnix:        1764879458,
			DeadlineUnix:       0,
			CommentCount:       0,
		},
		data)

	data, exists, err = getIssueIndexerData(t.Context(), 102)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t,
		&internal.IndexerData{
			ID:                 102,
			RepoID:             32,
			IsPublic:           true,
			Index:              10,
			Title:              "This is an issue on a public repo in a public org",
			Content:            "Yada yada yada.",
			Comments:           []string{},
			IsPull:             false,
			IsClosed:           false,
			LabelIDs:           []int64{},
			NoLabel:            true,
			MilestoneID:        0,
			ProjectID:          0,
			ProjectColumnID:    0,
			PosterID:           2,
			AssigneeIDs:        []int64{0},
			MentionIDs:         []int64(nil),
			ReviewedIDs:        []int64{},
			ReviewRequestedIDs: []int64{},
			SubscriberIDs:      []int64{},
			UpdatedUnix:        1764879458,
			CreatedUnix:        1764879458,
			DeadlineUnix:       0,
			CommentCount:       0,
		},
		data)
}
