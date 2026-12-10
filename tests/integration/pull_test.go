// Copyright 2024 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/perm"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unit"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/modules/gitrepo"
	repo_module "forgejo.org/modules/repository"
	pull_service "forgejo.org/services/pull"
	repo_service "forgejo.org/services/repository"
	files_service "forgejo.org/services/repository/files"
	"forgejo.org/tests"
	"forgejo.org/tests/forgery"

	gouuid "github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestViewPulls(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	req := NewRequest(t, "GET", "/user2/repo1/pulls")
	resp := MakeRequest(t, req, http.StatusOK)

	htmlDoc := NewHTMLParser(t, resp.Body)
	search := htmlDoc.doc.Find(".list-header-search > .search > .input > input")
	placeholder, _ := search.Attr("placeholder")
	assert.Equal(t, "Search pull requests…", placeholder)
}

func TestViewPullsType(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 1})
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})

	session := loginUser(t, user.Name)
	req := NewRequest(t, "GET", repo.Link()+"/pulls")
	resp := session.MakeRequest(t, req, http.StatusOK)

	htmlDoc := NewHTMLParser(t, resp.Body)
	pullsType := htmlDoc.doc.Find(".list-header-type > .menu .item[href*=\"type=all\"]").First()
	assert.Equal(t, "All pull requests", pullsType.Text())
}

func TestPullViewConversation(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	req := NewRequest(t, "GET", "/user2/commitsonpr/pulls/1")
	resp := MakeRequest(t, req, http.StatusOK)

	htmlDoc := NewHTMLParser(t, resp.Body)

	t.Run("Commits", func(t *testing.T) {
		commitLists := htmlDoc.Find(".timeline-item.commits-list")
		assert.Equal(t, 4, commitLists.Length())

		commits := commitLists.Find(".singular-commit")
		assert.Equal(t, 10, commits.Length())

		// First one has not been affected by a force push, therefore it's still part of the
		// PR and should link to the PR-scoped review tab
		firstCommit := commits.Eq(0)
		firstCommitMessageHref, _ := firstCommit.Find("a.default-link").Attr("href")
		firstCommitShaHref, _ := firstCommit.Find("a.sha.label").Attr("href")
		assert.Equal(t, "/user2/commitsonpr/pulls/1/commits/4ca8bcaf27e28504df7bf996819665986b01c847", firstCommitMessageHref)
		assert.Equal(t, "/user2/commitsonpr/pulls/1/commits/4ca8bcaf27e28504df7bf996819665986b01c847", firstCommitShaHref)

		// The fifth commit has been overwritten by a force push.
		// Attempting to view the old one in the review tab won't work:
		req := NewRequest(t, "GET", "/user2/commitsonpr/pulls/1/commits/3e64625bd6eb5bcba69ac97de6c8f507402df861")
		MakeRequest(t, req, http.StatusNotFound)

		// Therefore, this commit should link to the non-PR commit view instead
		fifthCommit := commits.Eq(4)
		fifthCommitMessageHref, _ := fifthCommit.Find("a.default-link").Attr("href")
		fifthCommitShaHref, _ := fifthCommit.Find("a.sha.label").Attr("href")
		assert.Equal(t, "/user2/commitsonpr/commit/3e64625bd6eb5bcba69ac97de6c8f507402df861", fifthCommitMessageHref)
		assert.Equal(t, "/user2/commitsonpr/commit/3e64625bd6eb5bcba69ac97de6c8f507402df861", fifthCommitShaHref)
	})
}

func TestPullManuallyMergeWarning(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	user2 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	session := loginUser(t, user2.Name)

	warningMessage := `Warning: The "Autodetect manual merge" setting is not enabled for this repository, you will have to mark this pull request as manually merged afterwards.`
	t.Run("Autodetect disabled", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		req := NewRequest(t, "GET", "/user2/repo1/pulls/3")
		resp := session.MakeRequest(t, req, http.StatusOK)

		htmlDoc := NewHTMLParser(t, resp.Body)
		mergeInstructions := htmlDoc.Find("#merge-instructions").Text()
		assert.Contains(t, mergeInstructions, warningMessage)
	})

	pullRequestUnit := unittest.AssertExistsAndLoadBean(t, &repo_model.RepoUnit{RepoID: 1, Type: unit.TypePullRequests})
	config := pullRequestUnit.PullRequestsConfig()
	config.AutodetectManualMerge = true
	_, err := db.GetEngine(db.DefaultContext).ID(pullRequestUnit.ID).Cols("config").Update(pullRequestUnit)
	require.NoError(t, err)

	t.Run("Autodetect enabled", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		req := NewRequest(t, "GET", "/user2/repo1/pulls/3")
		resp := session.MakeRequest(t, req, http.StatusOK)

		htmlDoc := NewHTMLParser(t, resp.Body)
		mergeInstructions := htmlDoc.Find("#merge-instructions").Text()
		assert.NotContains(t, mergeInstructions, warningMessage)
	})
}

func TestPullCombinedReviewRequest(t *testing.T) {
	defer unittest.OverrideFixtures("tests/integration/fixtures/TestPullCombinedReviewRequest")()
	defer tests.PrepareTestEnv(t)()

	session := loginUser(t, "user2")

	helper := func(t *testing.T, action, userID, expectedText string) {
		t.Helper()

		req := NewRequestWithValues(t, "POST", "/user2/repo1/pulls/request_review", map[string]string{
			"issue_ids": "3",
			"action":    action,
			"id":        userID,
		})
		session.MakeRequest(t, req, http.StatusOK)

		req = NewRequest(t, "GET", "/user2/repo1/pulls/3")
		resp := session.MakeRequest(t, req, http.StatusOK)
		htmlDoc := NewHTMLParser(t, resp.Body)

		assert.Contains(t, htmlDoc.Find(".timeline-item:has(.review-request-list)").Last().Text(), expectedText)
	}

	helper(t, "detach", "2", "refused to review")
	helper(t, "attach", "4", "requested reviews from user4 and removed review requests for user2")
	helper(t, "attach", "9", "requested reviews from user4, user9 and removed review requests for user2")
	helper(t, "attach", "2", "requested reviews from user4, user9")
	helper(t, "detach", "4", "requested review from user9")
	helper(t, "detach", "11", "requested reviews from user9 and removed review requests for user11")
	helper(t, "detach", "9", "removed review request for user11")
	helper(t, "detach", "2", "removed review requests for user11, user2")
}

func TestShowMergeForManualMerge(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	// Only allow manual merge strategy for this repository.
	pullRepoUnit := unittest.AssertExistsAndLoadBean(t, &repo_model.RepoUnit{ID: 5, RepoID: 1, Type: unit.TypePullRequests})
	pullRepoUnit.Config = &repo_model.PullRequestsConfig{
		AllowManualMerge:  true,
		DefaultMergeStyle: repo_model.MergeStyleManuallyMerged,
	}
	repo_model.UpdateRepoUnit(t.Context(), pullRepoUnit)

	session := loginUser(t, "user2")

	req := NewRequest(t, "GET", "/user2/repo1/pulls/5")
	resp := session.MakeRequest(t, req, http.StatusOK)

	// Assert that the mergebox is shown.
	htmlDoc := NewHTMLParser(t, resp.Body)
	htmlDoc.AssertElement(t, "#pull-request-merge-form", true)
}

func TestPullUrlHandling(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	t.Run("Overview correct", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		req := NewRequest(t, "GET", "/user2/repo1/pulls")
		MakeRequest(t, req, http.StatusOK)
	})

	t.Run("Pull correct", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		req := NewRequest(t, "GET", "/user2/repo1/pulls/5")
		MakeRequest(t, req, http.StatusOK)
	})

	t.Run("Overview left-padded", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		req := NewRequest(t, "GET", "/user2/repo1/extra_text_pulls")
		MakeRequest(t, req, http.StatusNotFound)
	})

	t.Run("Overview right-padded", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		req := NewRequest(t, "GET", "/user2/repo1/pulls_extra_text")
		MakeRequest(t, req, http.StatusNotFound)
	})

	t.Run("Pull left-padded", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		req := NewRequest(t, "GET", "/user2/repo1/extra_text_pulls/5")
		MakeRequest(t, req, http.StatusNotFound)
	})

	t.Run("Pull right-padded", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		req := NewRequest(t, "GET", "/user2/repo1/pulls_extra_text/5")
		MakeRequest(t, req, http.StatusNotFound)
	})

	t.Run("POST Title correct", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		session := loginUser(t, "user2")

		req := NewRequestWithValues(t, "POST", "/user2/repo1/issues/5/title", map[string]string{"title": "test"})
		session.MakeRequest(t, req, http.StatusOK)
	})

	t.Run("POST Title padded", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		session := loginUser(t, "user2")

		req := NewRequestWithValues(t, "POST", "/user2/repo1/issues_extra_text/5/title", map[string]string{"title": "test"})
		session.MakeRequest(t, req, http.StatusNotFound)
	})

	t.Run("Pull content overview correct", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		req := NewRequest(t, "GET", "/user2/repo1/pulls/5/content-history/overview")
		MakeRequest(t, req, http.StatusOK)
	})

	t.Run("Pull content overview left-padded", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		req := NewRequest(t, "GET", "/user2/repo1/extra_text_pulls/5/content-history/overview")
		MakeRequest(t, req, http.StatusNotFound)
	})
}

func TestPullRequestRequiresHeadVisibility(t *testing.T) {
	var origRepo *repo_model.Repository
	var forkRepo *repo_model.Repository
	var forkUser *user_model.User
	var err error

	makeChange := func(t *testing.T) string {
		require.NoError(t, origRepo.LoadOwner(t.Context()))
		resp, err := files_service.ChangeRepoFiles(git.DefaultContext, origRepo, origRepo.Owner, &files_service.ChangeRepoFilesOptions{
			Files: []*files_service.ChangeRepoFile{
				{
					Operation:     "create",
					TreePath:      gouuid.New().String(),
					ContentReader: strings.NewReader("File contents"),
				},
			},
			Message:   "Add File on branch main",
			OldBranch: "main",
			NewBranch: "main",
			Author: &files_service.IdentityOptions{
				Name:  origRepo.Owner.Name,
				Email: origRepo.Owner.Email,
			},
			Committer: &files_service.IdentityOptions{
				Name:  origRepo.Owner.Name,
				Email: origRepo.Owner.Email,
			},
			Dates: &files_service.CommitDateOptions{
				Author:    time.Now(),
				Committer: time.Now(),
			},
		})
		require.NoError(t, err)
		return resp.Commit.SHA
	}

	onApplicationRun(t, func(t *testing.T, giteaURL *url.URL) {
		origRepo = forgery.CreateRepository(t, nil, &forgery.CreateRepositoryOptions{
			Files:     forgery.FilesInit{}, // ensure an initial commit is present
			IsPrivate: true,
		})

		forkUser = unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})

		// Allow forkUser read access to the private origRepo:
		require.NoError(t, repo_module.AddCollaborator(t.Context(), origRepo, forkUser))
		require.NoError(t, repo_module.ChangeCollaborationAccessMode(t.Context(), origRepo, forkUser.ID, perm.AccessModeRead))

		// Fork origRepo as user2:
		forkRepo, err = repo_service.ForkRepositoryAndUpdates(t.Context(), forkUser, forkUser, repo_service.ForkRepoOptions{
			BaseRepo:    origRepo,
			Name:        "repo-pr-update",
			Description: "desc",
		})
		require.NoError(t, err)
		assert.NotNil(t, forkRepo)

		// Create a pull request that would update the fork's `main` branch from the orig's `main` branch.  This makes
		// the fork the base, and the orig the head of the PR.  The PR is a bit backwards from a normal process, but
		// aside from being atypical this is permitted:
		pullIssue := &issues_model.Issue{
			RepoID:   forkRepo.ID,
			Title:    "Pull OrigRepo:main into Fork:main",
			PosterID: forkUser.ID,
			Poster:   forkUser,
			IsPull:   true,
		}
		pullRequest := &issues_model.PullRequest{
			HeadRepoID:          origRepo.ID,
			BaseRepoID:          forkRepo.ID,
			HeadBranch:          "main",
			BaseBranch:          "main",
			HeadRepo:            origRepo,
			BaseRepo:            forkRepo,
			Type:                issues_model.PullRequestGitea,
			AllowMaintainerEdit: true,
		}
		err = pull_service.NewPullRequest(git.DefaultContext, forkRepo, pullIssue, nil, nil, pullRequest, nil)
		require.NoError(t, err)

		// Now theoretically pushing to origRepo:main will update the pull request, and push the contents of the head
		// (orig repo) into the fork:
		origSHA1 := makeChange(t)
		// Note: Forgejo's TestPullRequest is async and doesn't use a queue, so we need Eventually...
		testPullRequestStart := time.Now()
		require.EventuallyWithT(t, func(t *assert.CollectT) {
			forkGitRepo, err := gitrepo.OpenRepository(git.DefaultContext, forkRepo)
			require.NoError(t, err)
			defer forkGitRepo.Close()
			sha, err := forkGitRepo.GetRefCommitID(pullRequest.GetGitRefName())
			require.NoError(t, err)
			assert.Equal(t, origSHA1, sha)
		}, 10*time.Second, 50*time.Millisecond)
		testPullRequestEnd := time.Now()

		// But if forkUser, the creator of pullRequest, loses read access to origRepo...
		require.NoError(t, repo_module.DeleteCollaboration(t.Context(), origRepo, forkUser.ID))

		// Then an update to origRepo:main should no longer appear in the fork repository or the PR from origRepo:main to fork:main.
		origSHA2 := makeChange(t)
		// Note: Forgejo's TestPullRequest is async and doesn't use a queue, and we're trying to prove a negative
		// impact, so we need to wait a reasonable amount of time that TestPullRequest usually takes and then ensure
		// nothing occurred.  We wait 2x the time it took to pass earlier.  Typically this is just a few ms anyway.
		duration := testPullRequestEnd.Sub(testPullRequestStart) * 2
		t.Logf("waiting %s", duration.String())
		time.Sleep(duration)
		func() {
			forkGitRepo, err := gitrepo.OpenRepository(git.DefaultContext, forkRepo)
			require.NoError(t, err)
			defer forkGitRepo.Close()
			sha, err := forkGitRepo.GetRefCommitID(pullRequest.GetGitRefName())
			require.NoError(t, err)
			assert.Equal(t, origSHA1, sha, "especially must not be origSHA2, which is %q", origSHA2)
		}()
	})
}
