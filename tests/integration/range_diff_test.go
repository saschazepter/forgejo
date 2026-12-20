// Copyright 2026 The Forgejo Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/tests"
	"forgejo.org/tests/forgery"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRangeDiff(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		user2 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		session := loginUser(t, user2.LoginName)

		t.Run("Success", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			urls := []string{
				"/user2/commitsonpr/range-diff/cbff181af4c9c7fee3cf6c106699e07d9a3f54e6..1978192d98bb1b65e11c2cf37da854fbf94bffd6/cbff181af4c9c7fee3cf6c106699e07d9a3f54e6..9b93963cf6de4dc33f915bb67f192d099c301f43",
				"/user2/commitsonpr/range-diff/cbff181..1978192/cbff181..9b93963", // short refs should still be resolved and render full-length links
			}
			for _, u := range urls {
				req := NewRequest(t, "GET", u)
				resp := session.MakeRequest(t, req, http.StatusOK)
				doc := NewHTMLParser(t, resp.Body)

				// "Comparing commit set from a..b against commit set from c..d"; check that links exist:
				doc.AssertElement(t, ".range-diff-description a:nth-child(1)[href='/user2/commitsonpr/commit/cbff181af4c9c7fee3cf6c106699e07d9a3f54e6']", true)
				doc.AssertElement(t, ".range-diff-description a:nth-child(2)[href='/user2/commitsonpr/commit/1978192d98bb1b65e11c2cf37da854fbf94bffd6']", true)
				doc.AssertElement(t, ".range-diff-description a:nth-child(3)[href='/user2/commitsonpr/commit/cbff181af4c9c7fee3cf6c106699e07d9a3f54e6']", true)
				doc.AssertElement(t, ".range-diff-description a:nth-child(4)[href='/user2/commitsonpr/commit/9b93963cf6de4dc33f915bb67f192d099c301f43']", true)
			}
		})

		t.Run("Malformed URL", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()
			// "a..b" missing two components in either commit set:
			session.MakeRequest(t, NewRequest(t, "GET", "/user2/commitsonpr/range-diff/cbff181/cbff181..9b93963"), http.StatusBadRequest)
			session.MakeRequest(t, NewRequest(t, "GET", "/user2/commitsonpr/range-diff/cbff181..1978192/cbff181"), http.StatusBadRequest)
		})

		t.Run("Missing Ref", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()
			session.MakeRequest(t, NewRequest(t, "GET", "/user2/commitsonpr/range-diff/bad..1978192/cbff181..9b93963"), http.StatusNotFound)
			session.MakeRequest(t, NewRequest(t, "GET", "/user2/commitsonpr/range-diff/cbff181..bad/cbff181..9b93963"), http.StatusNotFound)
			session.MakeRequest(t, NewRequest(t, "GET", "/user2/commitsonpr/range-diff/cbff181..1978192/bad..9b93963"), http.StatusNotFound)
			session.MakeRequest(t, NewRequest(t, "GET", "/user2/commitsonpr/range-diff/cbff181..1978192/cbff181..bad"), http.StatusNotFound)
		})

		t.Run("Display Each Commit Modification Type", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			repo := forgery.CreateRepository(t, user2, &forgery.CreateRepositoryOptions{
				Files: forgery.MapFS{
					"README.md": forgery.MapFile("This is the base README file.\n"),
				},
			})

			// Clone to create a working directory for editing.
			repoURL := fmt.Sprintf("%s%s.git", u.String(), repo.FullName())
			clonePath := forcePushRefClone(t, repoURL, user2.Name)
			leftBaseCommitID := forcePushRefRevParse(t, clonePath, "main")

			// From the base branch, we want to create two series of commits that are similar, but exercise each of the
			// commit differences: equal, added, removed, and changed.
			leftBranch, rightBranch := "left-branch", "right-branch"
			branches := []string{leftBranch, rightBranch}

			// Left branch creation:
			// "Add CONTRIBUTING.md" commit; this one will remain equal between the range-diff
			require.NoError(t, git.NewCommand(t.Context(), "switch", "-c").AddDynamicArguments(leftBranch, "main").Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, os.WriteFile(filepath.Join(clonePath, "CONTRIBUTING.md"), []byte("This is CONTRIBUTING.md.\n"), 0o600))
			require.NoError(t, git.NewCommand(t.Context(), "add", "CONTRIBUTING.md").Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, git.NewCommand(t.Context(), "commit", "-m", "Add CONTRIBUTING.md").Run(&git.RunOpts{Dir: clonePath}))
			equalCommitLeftID := forcePushRefRevParse(t, clonePath, leftBranch)
			// "Update LICENSE.txt" commit; this commit will be present in the left commit series, but absent in the right commit series.
			require.NoError(t, git.NewCommand(t.Context(), "switch").AddDynamicArguments(leftBranch).Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, os.WriteFile(filepath.Join(clonePath, "LICENSE.txt"), []byte("This is LICENSE.txt.\n"), 0o600))
			require.NoError(t, git.NewCommand(t.Context(), "add", "LICENSE.txt").Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, git.NewCommand(t.Context(), "commit", "-m", "Update LICENSE.txt").Run(&git.RunOpts{Dir: clonePath}))
			absentCommitLeftID := forcePushRefRevParse(t, clonePath, leftBranch)
			// "Add unit tests" commit; this commit will be present in both branches but modified.
			require.NoError(t, git.NewCommand(t.Context(), "switch").AddDynamicArguments(leftBranch).Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, os.WriteFile(filepath.Join(clonePath, "main_test.py"), []byte("Line 1\nLine 2\nLine 3\nLine 4\nLine 5\n"), 0o600))
			require.NoError(t, git.NewCommand(t.Context(), "add", "main_test.py").Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, git.NewCommand(t.Context(), "commit", "-m", "Add unit tests").Run(&git.RunOpts{Dir: clonePath}))
			modifiedCommitLeftID := forcePushRefRevParse(t, clonePath, leftBranch)

			// Create a new base commit in `main`, so that range-diff has different bases between the two commit ranges:
			require.NoError(t, git.NewCommand(t.Context(), "switch", "main").Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, git.NewCommand(t.Context(), "commit", "--allow-empty", "-m", "empty main commit").Run(&git.RunOpts{Dir: clonePath}))
			rightBaseCommitID := forcePushRefRevParse(t, clonePath, "main")

			// Right branch creation:
			require.NoError(t, git.NewCommand(t.Context(), "switch", "-c").AddDynamicArguments(rightBranch, "main").Run(&git.RunOpts{Dir: clonePath}))
			// Import equal commit
			require.NoError(t, git.NewCommand(t.Context(), "cherry-pick").AddDynamicArguments(equalCommitLeftID).Run(&git.RunOpts{Dir: clonePath}))
			equalCommitRightID := forcePushRefRevParse(t, clonePath, rightBranch)
			// Create a new commit that is unique to the right branch
			require.NoError(t, os.WriteFile(filepath.Join(clonePath, "RELEASE-NOTES.md"), []byte("This is RELEASE-NOTES.md.\n"), 0o600))
			require.NoError(t, git.NewCommand(t.Context(), "add", "RELEASE-NOTES.md").Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, git.NewCommand(t.Context(), "commit", "-m", "Create RELEASE-NOTES.md").Run(&git.RunOpts{Dir: clonePath}))
			addedCommitRightID := forcePushRefRevParse(t, clonePath, rightBranch)
			// Import and tweak the "Add unit tests" commit:
			require.NoError(t, git.NewCommand(t.Context(), "cherry-pick").AddDynamicArguments(modifiedCommitLeftID).Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, git.NewCommand(t.Context(), "commit", "--amend", "-m", "Add unit tests (in Python)").Run(&git.RunOpts{Dir: clonePath}))
			modifiedCommitRightID := forcePushRefRevParse(t, clonePath, rightBranch)

			leftHeadCommitID := forcePushRefRevParse(t, clonePath, leftBranch)
			rightHeadCommitID := forcePushRefRevParse(t, clonePath, rightBranch)
			for _, branch := range branches {
				require.NoError(t, git.NewCommand(t.Context(), "push", "origin").AddDynamicArguments(branch).Run(&git.RunOpts{Dir: clonePath}))
			}

			if git.CheckGitVersionAtLeast("2.40") != nil {
				// `git range-diff` added support for `--abbrev` in 2.40
				// (https://github.com/git/git/commit/2b15969f61425afb2f1e67aa48ea73d2f10d8eb9).  Before then, the
				// range-diff command will work but it will output only the first 7 characters of the commit ID.  This
				// is OK, but will affect the commit links that are generated:
				equalCommitLeftID = equalCommitLeftID[:7]
				equalCommitRightID = equalCommitRightID[:7]
				absentCommitLeftID = absentCommitLeftID[:7]
				addedCommitRightID = addedCommitRightID[:7]
				modifiedCommitLeftID = modifiedCommitLeftID[:7]
				modifiedCommitRightID = modifiedCommitRightID[:7]
			}

			req := NewRequestf(t, "GET", "/user2/%s/range-diff/%s..%s/%s..%s", repo.Name, leftBaseCommitID, leftHeadCommitID, rightBaseCommitID, rightHeadCommitID)
			resp := session.MakeRequest(t, req, http.StatusOK)
			doc := NewHTMLParser(t, resp.Body)
			doc.AssertElement(t, "#clean-rebase", false)

			doc.AssertElementPredicate(t, "#range-diff-list .flex-item:nth-child(1)", func(listItem *goquery.Selection) {
				title := listItem.Find(".flex-item-title")
				require.Equal(t, 1, title.Length())
				assert.Equal(t, "Add CONTRIBUTING.md", title.Text())

				body := listItem.Find(".flex-item-body")
				require.Equal(t, 1, body.Length())
				assert.Contains(t, body.Text(), "has the same content as commit")
				assert.Equal(t, 1, body.Find(fmt.Sprintf("a[href='/user2/%s/commit/%s']", repo.Name, equalCommitLeftID)).Length())
				assert.Equal(t, 1, body.Find(fmt.Sprintf("a[href='/user2/%s/commit/%s']", repo.Name, equalCommitRightID)).Length())
			})

			doc.AssertElementPredicate(t, "#range-diff-list .flex-item:nth-child(2)", func(listItem *goquery.Selection) {
				title := listItem.Find(".flex-item-title")
				require.Equal(t, 1, title.Length())
				assert.Equal(t, "Update LICENSE.txt", title.Text())

				body := listItem.Find(".flex-item-body")
				require.Equal(t, 1, body.Length())
				assert.Contains(t, body.Text(), "was removed from the commit set")
				assert.Equal(t, 1, body.Find(fmt.Sprintf("a[href='/user2/%s/commit/%s']", repo.Name, absentCommitLeftID)).Length())
			})

			doc.AssertElementPredicate(t, "#range-diff-list .flex-item:nth-child(3)", func(listItem *goquery.Selection) {
				title := listItem.Find(".flex-item-title")
				require.Equal(t, 1, title.Length())
				assert.Equal(t, "Create RELEASE-NOTES.md", title.Text())

				body := listItem.Find(".flex-item-body")
				require.Equal(t, 1, body.Length())
				assert.Contains(t, body.Text(), "was added to the commit set")
				assert.Equal(t, 1, body.Find(fmt.Sprintf("a[href='/user2/%s/commit/%s']", repo.Name, addedCommitRightID)).Length())
			})

			doc.AssertElementPredicate(t, "#range-diff-list .flex-item:nth-child(4)", func(listItem *goquery.Selection) {
				title := listItem.Find(".flex-item-title")
				require.Equal(t, 1, title.Length())
				assert.Equal(t, "Add unit tests", title.Text())

				body := listItem.Find(".flex-item-body")
				require.Equal(t, 1, body.Length())
				assert.Contains(t, body.Text(), "was modified into the commit")
				assert.Equal(t, 1, body.Find(fmt.Sprintf("a[href='/user2/%s/commit/%s']", repo.Name, modifiedCommitLeftID)).Length())
				assert.Equal(t, 1, body.Find(fmt.Sprintf("a[href='/user2/%s/commit/%s']", repo.Name, modifiedCommitRightID)).Length())
			})
		})

		t.Run("Limit Range-Diff Size", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			repo := forgery.CreateRepository(t, user2, &forgery.CreateRepositoryOptions{
				Files: forgery.MapFS{
					"README.md": forgery.MapFile("This is the base README file.\n"),
				},
			})

			// Clone to create a working directory for editing.
			repoURL := fmt.Sprintf("%s%s.git", u.String(), repo.FullName())
			clonePath := forcePushRefClone(t, repoURL, user2.Name)
			baseCommitID := forcePushRefRevParse(t, clonePath, "main")

			// Create a branch with > 100 commits on it:
			require.NoError(t, git.NewCommand(t.Context(), "switch", "-c", "branch", "main").Run(&git.RunOpts{Dir: clonePath}))
			for i := range 102 {
				require.NoError(t, git.NewCommand(t.Context(), "commit", "--allow-empty", "-m").AddDynamicArguments(fmt.Sprintf("commit %d", i)).Run(&git.RunOpts{Dir: clonePath}))
			}
			headCommitID := forcePushRefRevParse(t, clonePath, "branch")
			require.NoError(t, git.NewCommand(t.Context(), "push", "origin", "branch").Run(&git.RunOpts{Dir: clonePath}))

			session.MakeRequest(t,
				NewRequestf(t, "GET", "/user2/%s/range-diff/%s..%s/%s..%s", repo.Name, "main", "main", baseCommitID, headCommitID),
				http.StatusBadRequest)
			session.MakeRequest(t,
				NewRequestf(t, "GET", "/user2/%s/range-diff/%s..%s/%s..%s", repo.Name, baseCommitID, headCommitID, "main", "main"),
				http.StatusBadRequest)
		})

		t.Run("Clean Rebase", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			repo := forgery.CreateRepository(t, user2, &forgery.CreateRepositoryOptions{
				Files: forgery.MapFS{
					"README.md": forgery.MapFile("This is the base README file.\n"),
				},
			})

			// Clone to create a working directory for editing.
			repoURL := fmt.Sprintf("%s%s.git", u.String(), repo.FullName())
			clonePath := forcePushRefClone(t, repoURL, user2.Name)
			leftBaseCommitID := forcePushRefRevParse(t, clonePath, "main")

			// From the base branch, we want to create two series of commits that are similar, but exercise each of the
			// commit differences: equal, added, removed, and changed.
			leftBranch, rightBranch := "left-branch", "right-branch"
			branches := []string{leftBranch, rightBranch}

			// Left branch creation:
			require.NoError(t, git.NewCommand(t.Context(), "switch", "-c").AddDynamicArguments(leftBranch, "main").Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, os.WriteFile(filepath.Join(clonePath, "CONTRIBUTING.md"), []byte("This is CONTRIBUTING.md.\n"), 0o600))
			require.NoError(t, git.NewCommand(t.Context(), "add", "CONTRIBUTING.md").Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, git.NewCommand(t.Context(), "commit", "-m", "Add CONTRIBUTING.md").Run(&git.RunOpts{Dir: clonePath}))
			equalCommitLeftID := forcePushRefRevParse(t, clonePath, leftBranch)

			// Create a new base commit in `main`, so that range-diff has different bases between the two commit ranges:
			require.NoError(t, git.NewCommand(t.Context(), "switch", "main").Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, git.NewCommand(t.Context(), "commit", "--allow-empty", "-m", "empty main commit").Run(&git.RunOpts{Dir: clonePath}))
			rightBaseCommitID := forcePushRefRevParse(t, clonePath, "main")

			// Right branch creation:
			require.NoError(t, git.NewCommand(t.Context(), "switch", "-c").AddDynamicArguments(rightBranch, "main").Run(&git.RunOpts{Dir: clonePath}))
			require.NoError(t, git.NewCommand(t.Context(), "cherry-pick").AddDynamicArguments(equalCommitLeftID).Run(&git.RunOpts{Dir: clonePath}))

			leftHeadCommitID := forcePushRefRevParse(t, clonePath, leftBranch)
			rightHeadCommitID := forcePushRefRevParse(t, clonePath, rightBranch)
			for _, branch := range branches {
				require.NoError(t, git.NewCommand(t.Context(), "push", "origin").AddDynamicArguments(branch).Run(&git.RunOpts{Dir: clonePath}))
			}

			req := NewRequestf(t, "GET", "/user2/%s/range-diff/%s..%s/%s..%s", repo.Name, leftBaseCommitID, leftHeadCommitID, rightBaseCommitID, rightHeadCommitID)
			resp := session.MakeRequest(t, req, http.StatusOK)
			doc := NewHTMLParser(t, resp.Body)

			doc.AssertElement(t, "#clean-rebase", true)
		})
	})
}

func TestRangeDiffFileComparison(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		user2 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		session := loginUser(t, user2.LoginName)

		repo := forgery.CreateRepository(t, user2, &forgery.CreateRepositoryOptions{
			Files: forgery.MapFS{
				"README.md": forgery.MapFile("This is the base REAMDE.md.\n"),
				"file1.md":  forgery.MapFile("This is the base file1.md.\n"),
				"file2.md":  forgery.MapFile("This is the base file2.md.\n"),
				"file3.md":  forgery.MapFile("This is the base file3.md.\n"),
				"file4.md":  forgery.MapFile("This is the base file4.md.\n"),
				"file5.md":  forgery.MapFile("This is the base file5.md.\n"),
				"file6.md":  forgery.MapFile("This is the base file6.md.\n"),
			},
		})

		// Clone to create a working directory for editing.
		repoURL := fmt.Sprintf("%s%s.git", u.String(), repo.FullName())
		clonePath := forcePushRefClone(t, repoURL, user2.Name)
		baseCommitID := forcePushRefRevParse(t, clonePath, "main")
		branchName := "my-branch"

		// From the base branch, we want to create a commit that exercises all the modification types for files (add,
		// modify, delete, rename), twice.  Then we'll amend that commit and change the second modification to a
		// different modification type.  We can then do a range-diff on the two commits to verify we see the different
		// modifications being recorded.
		//
		// The goal isn't to replicate all the testing that is done in patch_compare_test.go, but just to check that its
		// output comes through to the Web UI and is displayed.
		require.NoError(t, git.NewCommand(t.Context(), "switch", "-c").AddDynamicArguments(branchName, "main").Run(&git.RunOpts{Dir: clonePath}))

		// Before we get to the files that we're going to vary between the commits, we need to create some content that
		// we're going to keep the same.  If there's too many differences, then `git range-diff` will decide that an
		// entire commit is removed and an entire commit added, rather than showing us diffs.  So, create some base
		// content that we'll keep the same in both commits:
		for i := range 25 {
			require.NoError(t, os.WriteFile(filepath.Join(clonePath, fmt.Sprintf("file%d.md", i+25)), []byte("This is content that doesn't change between commits.\n"), 0o600))
			require.NoError(t, git.NewCommand(t.Context(), "add", ".").Run(&git.RunOpts{Dir: clonePath}))
		}

		// Modify two files; file1 & file2:
		require.NoError(t, os.WriteFile(filepath.Join(clonePath, "file1.md"), []byte("This is left-side file1.md.\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(clonePath, "file2.md"), []byte("This is left-side file1.md.\n"), 0o600))
		require.NoError(t, git.NewCommand(t.Context(), "add", "file1.md", "file2.md").Run(&git.RunOpts{Dir: clonePath}))

		// Delete two files; file3 & file4:
		require.NoError(t, git.NewCommand(t.Context(), "rm", "file3.md", "file4.md").Run(&git.RunOpts{Dir: clonePath}))

		// Rename two files; file5 & file6:
		require.NoError(t, git.NewCommand(t.Context(), "mv", "file5.md", "file5-renamed.md").Run(&git.RunOpts{Dir: clonePath}))
		require.NoError(t, git.NewCommand(t.Context(), "mv", "file6.md", "file6-renamed.md").Run(&git.RunOpts{Dir: clonePath}))

		// Add two new files; file7 & file8:
		require.NoError(t, os.WriteFile(filepath.Join(clonePath, "file7.md"), []byte("This is left-side file7.md.\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(clonePath, "file8.md"), []byte("This is left-side file8.md.\n"), 0o600))
		require.NoError(t, git.NewCommand(t.Context(), "add", "file7.md", "file8.md").Run(&git.RunOpts{Dir: clonePath}))

		require.NoError(t, git.NewCommand(t.Context(), "commit", "-m", "Commit with a bunch of modifications").Run(&git.RunOpts{Dir: clonePath}))

		leftCommitID := forcePushRefRevParse(t, clonePath, branchName)
		require.NoError(t, git.NewCommand(t.Context(), "push", "origin").AddDynamicArguments(branchName).Run(&git.RunOpts{Dir: clonePath}))

		// For half the modifications, make an alternate modification instead:
		require.NoError(t, git.NewCommand(t.Context(), "checkout", "main", "file2.md", "file4.md", "file6.md").Run(&git.RunOpts{Dir: clonePath}))
		// file2: rename rather than modify
		require.NoError(t, git.NewCommand(t.Context(), "mv", "file2.md", "file2-renamed.md").Run(&git.RunOpts{Dir: clonePath}))
		// file4: modify rather than delete
		require.NoError(t, os.WriteFile(filepath.Join(clonePath, "file4.md"), []byte("This is right-side file4.md.\n"), 0o600))
		require.NoError(t, git.NewCommand(t.Context(), "add", "file4.md").Run(&git.RunOpts{Dir: clonePath}))
		// file6: delete rather than rename
		require.NoError(t, git.NewCommand(t.Context(), "rm", "--force", "file6.md", "file6-renamed.md").Run(&git.RunOpts{Dir: clonePath}))
		// file8: rename rather than delete
		require.NoError(t, git.NewCommand(t.Context(), "mv", "-f", "README.md", "file8.md").Run(&git.RunOpts{Dir: clonePath}))
		// amend the original commit
		require.NoError(t, git.NewCommand(t.Context(), "commit", "-a", "--amend", "--no-edit").Run(&git.RunOpts{Dir: clonePath}))

		rightCommitID := forcePushRefRevParse(t, clonePath, branchName)
		require.NoError(t, git.NewCommand(t.Context(), "push", "--force", "origin").AddDynamicArguments(branchName).Run(&git.RunOpts{Dir: clonePath}))

		req := NewRequestf(t, "GET", "/user2/%s/range-diff/%s..%s/%s..%s", repo.Name, baseCommitID, leftCommitID, baseCommitID, rightCommitID)
		resp := session.MakeRequest(t, req, http.StatusOK)
		doc := NewHTMLParser(t, resp.Body)
		doc.AssertElement(t, "#clean-rebase", false)

		normalize := func(txt string) string {
			txt = strings.ReplaceAll(txt, "\t", "")
			txt = strings.ReplaceAll(txt, "\n", "")
			return txt
		}
		normalized := []string{}
		doc.Find(".diff-file-name").Each(func(i int, s *goquery.Selection) {
			normalized = append(normalized, normalize(s.Text()))
		})
		require.Len(t, normalized, 5)

		// Adding file8.md in left, and renaming to that file in 8, doesn't get collapsed into one file change --
		// there's not really a way to do this with an add on the left side.  Instead, it is:
		// R README.md -> file8.md (right commit only)
		// A file8.md (left commit only)
		assert.Equal(t, "R README.md -> file8.mdright commit only", normalized[0])
		assert.Equal(t, "A file8.mdleft commit only", normalized[4])

		// Left: modified file2.md, right: renamed it:
		assert.Equal(t, "M file2.mddifferent modificationR file2.md -> file2-renamed.md", normalized[1])

		// Left: deleted file4, right: modified it:
		assert.Equal(t, "D file4.mddifferent modificationM file4.md", normalized[2])

		// Left: renamed file6, right: deleted it:
		assert.Equal(t, "R file6.md -> file6-renamed.mddifferent modificationD file6.md", normalized[3])
	})
}
