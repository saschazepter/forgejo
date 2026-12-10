// Copyright 2025 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/modules/json"
	"forgejo.org/modules/test"
	files_service "forgejo.org/services/repository/files"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepoCommitHeader(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	session := loginUser(t, "user2")

	t.Run("Verify commit info", func(t *testing.T) {
		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
		gitRepo, err := git.OpenRepository(git.DefaultContext, repo.RepoPath())
		require.NoError(t, err)
		defer gitRepo.Close()

		commit, err := gitRepo.GetCommit("65f1bf27bc3bf70f64657658635e66094edbcb4d")
		require.NoError(t, err)

		req := NewRequest(t, "GET", "/user2/repo1/commit/65f1bf27bc3bf70f64657658635e66094edbcb4d")
		resp := session.MakeRequest(t, req, http.StatusOK)

		htmlDoc := NewHTMLParser(t, resp.Body)

		summary := htmlDoc.Find(".commit-header h3")
		assert.Equal(t, commit.Summary(), strings.TrimSpace(summary.Text()))

		author := htmlDoc.Find(".commit-header-row .author strong").First()
		assert.Equal(t, commit.Author.Name, author.Text())

		committer := htmlDoc.Find(".commit-header-row .author strong").Last()
		assert.Equal(t, commit.Committer.Name, committer.Text())

		date, _ := htmlDoc.Find(".commit-header-row #authored-time relative-time").Attr("datetime")
		assert.Equal(t, commit.Author.When.Format(time.RFC3339), date)

		sha := htmlDoc.Find(".commit-header-row .sha.label")
		assert.Equal(t, commit.ID.String()[:10], sha.Find(".shortsha").Text())
	})

	t.Run("Verify parent commit ID", func(t *testing.T) {
		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 2})
		gitRepo, err := git.OpenRepository(git.DefaultContext, repo.RepoPath())
		require.NoError(t, err)
		defer gitRepo.Close()

		commit, err := gitRepo.GetCommit("205ac761f3326a7ebe416e8673760016450b5cec")
		require.NoError(t, err)

		req := NewRequest(t, "GET", "/user2/repo2/commit/205ac761f3326a7ebe416e8673760016450b5cec")
		resp := session.MakeRequest(t, req, http.StatusOK)

		htmlDoc := NewHTMLParser(t, resp.Body)

		shas := htmlDoc.Find(".commit-header-row .sha.label")
		assert.Equal(t, 2, shas.Length())

		parentSha := shas.First()
		parentHref, _ := parentSha.Attr("href")
		assert.Equal(t, "/user2/repo2/commit/2c54faec6c45d31c1abfaecdab471eac6633738a", parentHref)

		parentID, err := commit.ParentID(0)
		require.NoError(t, err)
		assert.Equal(t, parentID.String()[:10], parentSha.Find(".shortsha").Text())

		sha := shas.Last()
		assert.Equal(t, commit.ID.String()[:10], sha.Find(".shortsha").Text())
	})
}

func TestLastCommit(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	t.Run("Anonymous", func(t *testing.T) {
		req := NewRequest(t, "GET", "/user2/repo1/lastcommit/65f1bf27bc3bf70f64657658635e66094edbcb4d")
		MakeRequest(t, req, http.StatusOK)
	})

	t.Run("Signed in", func(t *testing.T) {
		session := loginUser(t, "user2")

		req := NewRequest(t, "GET", "/user2/repo1/lastcommit/65f1bf27bc3bf70f64657658635e66094edbcb4d")
		session.MakeRequest(t, req, http.StatusOK)
	})
}

func TestRepoCommitCoAuthors(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	session := loginUser(t, "user2")
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
	user2 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	user4 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})

	commit := func(path, trailers string) string {
		resp, err := files_service.ChangeRepoFiles(git.DefaultContext, repo, user2, &files_service.ChangeRepoFilesOptions{
			OldBranch: repo.DefaultBranch,
			Message:   "Add " + path + "\n\n" + trailers,
			Files:     []*files_service.ChangeRepoFile{{Operation: "create", TreePath: path, ContentReader: strings.NewReader(path)}},
		})
		require.NoError(t, err)
		return resp.Commit.SHA
	}
	// the base of a pull request with the commits below
	testCreateBranch(t, session, "user2", "repo1", "branch/master", "no-co-authors", http.StatusSeeOther)
	// user2 hides their e-mail address, so this is not the author address of their commits
	shaA := commit("zero.txt", "Co-authored-by: User Two <"+user2.Email+">")
	userTrailer := "Co-authored-by: User Four <" + user4.Email + ">"
	commit("one.txt", userTrailer)
	shaB := commit("two.txt", userTrailer+"\nCo-authored-by: Jane Doe <jane@example.com>")

	resp := session.MakeRequest(t, NewRequest(t, "GET", "/user2/repo1/commit/"+shaB), http.StatusOK)
	authors := NewHTMLParser(t, resp.Body).Find(".commit-header-row .author")
	// co-authors are avatars only, their name is in a tooltip
	assert.Equal(t, 1, authors.Find("a[href='/user4'][data-tooltip-content='user4'] img").Length())
	assert.Equal(t, 1, authors.Find("span[data-tooltip-content='Jane Doe'] img[title='jane@example.com']").Length())
	assert.NotContains(t, authors.Text(), "Jane Doe")
	// the avatar of the author links to their profile
	assert.Equal(t, 1, authors.Find("a[href='/user2'] img").Length())
	assert.Contains(t, authors.Text(), "co-authored by")

	// another e-mail address of the author is not shown as a co-author
	resp = session.MakeRequest(t, NewRequest(t, "GET", "/user2/repo1/commit/"+shaA), http.StatusOK)
	assert.NotContains(t, NewHTMLParser(t, resp.Body).Find(".commit-header-row .author").Text(), "co-authored by")

	resp = session.MakeRequest(t, NewRequest(t, "GET", "/user2/repo1/commits/branch/master"), http.StatusOK)
	rows := NewHTMLParser(t, resp.Body).Find("#commits-table tbody tr")
	assert.Equal(t, "3 authors", strings.TrimSpace(rows.Eq(0).Find("td.author .author-wrapper").Text()))
	assert.Equal(t, "2 authors", strings.TrimSpace(rows.Eq(1).Find("td.author .author-wrapper").Text()))
	// the names are in a tooltip, and the avatar of the author links to their profile
	assert.Equal(t, 1, rows.Eq(1).Find("td.author .author-wrapper[data-tooltip-content='User Two, User Four']").Length())
	assert.Equal(t, 1, rows.Eq(0).Find("td.author a[href='/user2'] img").Length())

	resp = testPullCreate(t, session, "user2", "repo1", false, "no-co-authors", "master", "co-authors")
	resp = session.MakeRequest(t, NewRequest(t, "GET", test.RedirectURL(resp)+"/commits"), http.StatusOK)
	names := NewHTMLParser(t, resp.Body).Find(".commit .author .author-name")
	assert.Equal(t, 3, names.Length())
	assert.Equal(t, "3 authors", strings.TrimSpace(names.Filter("[data-tooltip-content='User Two, User Four, Jane Doe']").Text()))
	assert.Equal(t, "2 authors", strings.TrimSpace(names.Filter("[data-tooltip-content='User Two, User Four']").Text()))
	assert.Equal(t, 3, names.Parent().Find("a[href='/user2'] img").Length())

	var stats map[string]struct {
		TotalCommits int `json:"total_commits"`
	}
	require.Eventually(t, func() bool {
		resp := session.MakeRequest(t, NewRequest(t, "GET", "/user2/repo1/activity/contributors/data"), NoExpectedStatus)
		return resp.Code == http.StatusOK && json.Unmarshal(resp.Body.Bytes(), &stats) == nil
	}, 30*time.Second, 200*time.Millisecond)
	assert.Equal(t, 3, stats[user2.GetEmail()].TotalCommits, "an author who is also a co-author is credited once")
	assert.Equal(t, 2, stats[user4.Email].TotalCommits)
	assert.Equal(t, 1, stats["jane@example.com"].TotalCommits)
}
