// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forgejo.org/modules/optional"

	"github.com/sergi/go-diff/diffmatchpatch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPatchCompare(t *testing.T) {
	tmpDir := t.TempDir()

	err := InitRepository(t.Context(), tmpDir, false, Sha1ObjectFormat.Name())
	require.NoError(t, err)

	gitRepo, err := openRepositoryWithDefaultContext(tmpDir)
	require.NoError(t, err)
	defer gitRepo.Close()

	require.NoError(t, NewCommand(t.Context(), "switch", "-c", "main").Run(&RunOpts{Dir: tmpDir}))

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("aaa"), 0o600))
	require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
	require.NoError(t, NewCommand(t.Context(), "commit", "-m", "initial commit").Run(&RunOpts{Dir: tmpDir}))

	t.Run("Added File", func(t *testing.T) {
		t.Run("Only in Left", func(t *testing.T) {
			// Left commit adds a file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "a-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte("bbb"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "a-1")
			require.NoError(t, err)

			// Right commit is empty:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "a-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "a-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: true,
							FilePath:  "new-file",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						RightChange: optional.None[FileChangeHeader](),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffDelete, Text: "diff --git a/new-file b/new-file\nnew file mode 100644\nindex base..patch\n--- /dev/null\n+++ b/new-file\n@@ -0,0 +1 @@\n+bbb\n\\ No newline at end of file\n"},
						},
					},
				},
			}, compare)
		})

		t.Run("Only in Right", func(t *testing.T) {
			// Left commit is empty:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "b-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "b-1")
			require.NoError(t, err)

			// Right commit adds new file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "b-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte("bbb"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "b-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: true,
							FilePath:  "new-file",
						},
						LeftChange: optional.None[FileChangeHeader](),
						RightChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffInsert, Text: "diff --git a/new-file b/new-file\nnew file mode 100644\nindex base..patch\n--- /dev/null\n+++ b/new-file\n@@ -0,0 +1 @@\n+bbb\n\\ No newline at end of file\n"},
						},
					},
				},
			}, compare)
		})

		t.Run("Same Contents", func(t *testing.T) {
			// Left commit adds new file empty:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "k-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte("ccc"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "k-1")
			require.NoError(t, err)

			// Right commit adds new file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "k-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte("ccc"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "k-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: nil,
			}, compare)
		})

		t.Run("Different Contents", func(t *testing.T) {
			// Left commit adds new file empty:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "l-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte("bbb"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "l-1")
			require.NoError(t, err)

			// Right commit adds new file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "l-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte("ccc"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "l-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: true,
							FilePath:  "new-file",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						RightChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffEqual, Text: "diff --git a/new-file b/new-file\nnew file mode 100644\nindex base..patch\n--- /dev/null\n+++ b/new-file\n@@ -0,0 +1 @@\n"},
							{Type: diffmatchpatch.DiffDelete, Text: "+bbb\n"},
							{Type: diffmatchpatch.DiffInsert, Text: "+ccc\n"},
							{Type: diffmatchpatch.DiffEqual, Text: "\\ No newline at end of file\n"},
						},
					},
				},
			}, compare)
		})
	})

	t.Run("Removed File", func(t *testing.T) {
		t.Run("Only in Left", func(t *testing.T) {
			// Left commit removes a file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "c-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "rm", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "rm README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "c-1")
			require.NoError(t, err)

			// Right commit is empty:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "c-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "rm README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "c-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:         FileChangeDeleted,
							PreviousName: "README",
						}),
						RightChange: optional.None[FileChangeHeader](),
					},
				},
			}, compare)
		})

		t.Run("Only in Right", func(t *testing.T) {
			// Left commit is empty:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "d-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "rm README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "d-1")
			require.NoError(t, err)

			// Right commit removes a file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "d-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "rm", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "rm README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "d-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.None[FileChangeHeader](),
						RightChange: optional.Some(FileChangeHeader{
							Kind:         FileChangeDeleted,
							PreviousName: "README",
						}),
					},
				},
			}, compare)
		})

		t.Run("Removed in Both", func(t *testing.T) {
			// Left commit removes a file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "e-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "rm", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "rm README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "e-1")
			require.NoError(t, err)

			// Right commit also removes a file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "e-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "rm", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "rm README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "e-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				// Removal is the same, so the commits are equal.
				FileChanges: nil,
			}, compare)
		})
	})

	t.Run("Modified File", func(t *testing.T) {
		t.Run("Only in Left", func(t *testing.T) {
			// Left commit modifies existing file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "f-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("bbb"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "modify README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "f-1")
			require.NoError(t, err)

			// Right commit is empty:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "f-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "modify README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "f-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeModified,
							CurrentName: "README",
						}),
						RightChange: optional.None[FileChangeHeader](),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffDelete, Text: "diff --git a/README b/README\nindex base..patch 100644\n--- a/README\n+++ b/README\n@@ -1 +1 @@\n-aaa\n\\ No newline at end of file\n+bbb\n\\ No newline at end of file\n"},
						},
					},
				},
			}, compare)
		})

		t.Run("Only in Right", func(t *testing.T) {
			// Left commit is empty:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "g-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "modify README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "g-1")
			require.NoError(t, err)

			// Right commit modifies existing file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "g-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("bbb"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "modify README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "g-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.None[FileChangeHeader](),
						RightChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeModified,
							CurrentName: "README",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffInsert, Text: "diff --git a/README b/README\nindex base..patch 100644\n--- a/README\n+++ b/README\n@@ -1 +1 @@\n-aaa\n\\ No newline at end of file\n+bbb\n\\ No newline at end of file\n"},
						},
					},
				},
			}, compare)
		})

		t.Run("Same Contents", func(t *testing.T) {
			// Left commit modifies existing file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "m-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("bbb"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "modify README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "m-1")
			require.NoError(t, err)

			// Right commit modifies existing file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "m-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("bbb"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "modify README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "m-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: nil,
			}, compare)
		})

		t.Run("Different Contents", func(t *testing.T) {
			// Left commit modifies existing file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "n-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("bbb"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "modify README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "n-1")
			require.NoError(t, err)

			// Right commit modifies existing file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "n-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("ccc"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "modify README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "n-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeModified,
							CurrentName: "README",
						}),
						RightChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeModified,
							CurrentName: "README",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffEqual, Text: "diff --git a/README b/README\nindex base..patch 100644\n--- a/README\n+++ b/README\n@@ -1 +1 @@\n-aaa\n\\ No newline at end of file\n"},
							{Type: diffmatchpatch.DiffDelete, Text: "+bbb\n"},
							{Type: diffmatchpatch.DiffInsert, Text: "+ccc\n"},
							{Type: diffmatchpatch.DiffEqual, Text: "\\ No newline at end of file\n"},
						},
					},
				},
			}, compare)
		})

		t.Run("Different File Modes", func(t *testing.T) {
			// Left commit modifies existing file, but marks as executable:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "o-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("ccc"), 0o600))
			require.NoError(t, os.Chmod(filepath.Join(tmpDir, "README"), 0o755)) // make executable
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "modify README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "o-1")
			require.NoError(t, err)

			// Right commit modifies existing file, does not mark as executable:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "o-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("ccc"), 0o600)) // same contents, not executable
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "modify README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "o-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeModified,
							CurrentName: "README",
						}),
						RightChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeModified,
							CurrentName: "README",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffEqual, Text: "diff --git a/README b/README\n"},
							{Type: diffmatchpatch.DiffDelete, Text: "old mode 100644\nnew mode 100755\nindex base..patch\n"},
							{Type: diffmatchpatch.DiffInsert, Text: "index base..patch 100644\n"},
							{Type: diffmatchpatch.DiffEqual, Text: "--- a/README\n+++ b/README\n@@ -1 +1 @@\n-aaa\n\\ No newline at end of file\n+ccc\n\\ No newline at end of file\n"},
						},
					},
				},
			}, compare)
		})
	})

	t.Run("Renamed File", func(t *testing.T) {
		t.Run("Only in Left", func(t *testing.T) {
			// Left commit renames existing file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "h-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "mv", "README", "README.md").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "commit message").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "h-1")
			require.NoError(t, err)

			// Right commit is empty:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "h-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "commit message").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "h-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:         FileChangeRenamed,
							PreviousName: "README",
							CurrentName:  "README.md",
						}),
						RightChange: optional.None[FileChangeHeader](),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffDelete, Text: "diff --git a/README b/README.md\nrename from README\nrename to README.md\n"},
						},
					},
				},
			}, compare)
		})

		t.Run("Only in Right", func(t *testing.T) {
			// Left commit is empty:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "i-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "commit message").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "i-1")
			require.NoError(t, err)

			// Right commit renames existing file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "i-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "mv", "README", "README.md").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "commit message").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "i-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.None[FileChangeHeader](),
						RightChange: optional.Some(FileChangeHeader{
							Kind:         FileChangeRenamed,
							PreviousName: "README",
							CurrentName:  "README.md",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffInsert, Text: "diff --git a/README b/README.md\nrename from README\nrename to README.md\n"},
						},
					},
				},
			}, compare)
		})

		t.Run("Renamed to Same Target, Same Contents", func(t *testing.T) {
			// Right commit renames existing file, with no changes:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "j-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "mv", "README", "README.md").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "rename README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "j-1")
			require.NoError(t, err)

			// Right commit renames existing file, with no changes:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "j-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "mv", "README", "README.md").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "rename README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "j-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: nil,
			}, compare)
		})

		t.Run("Renamed to Same Target, Different Contents", func(t *testing.T) {
			// Need to establish a base commit with a larger file content in order to get rename detection with changes:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "p-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte(strings.Repeat("aaa\n", 100)), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "add larger README").Run(&RunOpts{Dir: tmpDir}))
			baseCommit, err := GetFullCommitID(t.Context(), tmpDir, "p-1")
			require.NoError(t, err)

			// Right commit renames existing file, with no changes:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "p-2").AddDynamicArguments(baseCommit).Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "mv", "README", "README.md").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "rename README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "p-2")
			require.NoError(t, err)

			// Right commit renames existing file, with few enough changes that git still considers it a rename:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "p-3").AddDynamicArguments(baseCommit).Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "mv", "README", "README.md").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README.md"), []byte(strings.Repeat("aaa\n", 50)+"bbb\n"+strings.Repeat("aaa\n", 50)), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "README.md").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "rename README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "p-3")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:         FileChangeRenamed,
							PreviousName: "README",
							CurrentName:  "README.md",
						}),
						RightChange: optional.Some(FileChangeHeader{
							Kind:         FileChangeRenamed,
							PreviousName: "README",
							CurrentName:  "README.md",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffEqual, Text: "diff --git a/README b/README.md\nrename from README\nrename to README.md\n"},
							{Type: diffmatchpatch.DiffInsert, Text: "index base..patch 100644\n--- a/README\n+++ b/README.md\n@@ -48,6 +48,7 @@ aaa\n aaa\n aaa\n aaa\n+bbb\n aaa\n aaa\n aaa\n"},
						},
					},
				},
			}, compare)
		})

		t.Run("Renamed to Different Target, Same Contents", func(t *testing.T) {
			// Right commit renames existing file, with no changes:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "q-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "mv", "README", "README.md").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "rename README").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "q-1")
			require.NoError(t, err)

			// Right commit renames existing file, with no changes:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "q-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "mv", "README", "README.rst").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "rename README").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "q-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:         FileChangeRenamed,
							PreviousName: "README",
							CurrentName:  "README.md",
						}),
						RightChange: optional.Some(FileChangeHeader{
							Kind:         FileChangeRenamed,
							PreviousName: "README",
							CurrentName:  "README.rst",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffDelete, Text: "diff --git a/README b/README.md\n"},
							{Type: diffmatchpatch.DiffInsert, Text: "diff --git a/README b/README.rst\n"},
							{Type: diffmatchpatch.DiffEqual, Text: "rename from README\n"},
							{Type: diffmatchpatch.DiffDelete, Text: "rename to README.md\n"},
							{Type: diffmatchpatch.DiffInsert, Text: "rename to README.rst\n"},
						},
					},
				},
			}, compare)
		})
	})

	t.Run("Different Changes", func(t *testing.T) {
		t.Run("Left Delete, Right Modify", func(t *testing.T) {
			// Left commit deletes existing file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "r-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "rm", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "commit message").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "r-1")
			require.NoError(t, err)

			// Right commit modifies file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "r-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("bbb"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "commit message").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "r-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:         FileChangeDeleted,
							PreviousName: "README",
						}),
						RightChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeModified,
							CurrentName: "README",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffInsert, Text: "diff --git a/README b/README\nindex base..patch 100644\n--- a/README\n+++ b/README\n@@ -1 +1 @@\n-aaa\n\\ No newline at end of file\n+bbb\n\\ No newline at end of file\n"},
						},
					},
				},
			}, compare)
		})

		t.Run("Left Modify, Right Delete", func(t *testing.T) {
			// Left commit modifies file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "s-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "README"), []byte("bbb"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "commit message").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "s-1")
			require.NoError(t, err)

			// Right commit deletes existing file:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "s-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "rm", "README").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "commit message").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "s-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: false,
							FilePath:  "README",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeModified,
							CurrentName: "README",
						}),
						RightChange: optional.Some(FileChangeHeader{
							Kind:         FileChangeDeleted,
							PreviousName: "README",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffDelete, Text: "diff --git a/README b/README\nindex base..patch 100644\n--- a/README\n+++ b/README\n@@ -1 +1 @@\n-aaa\n\\ No newline at end of file\n+bbb\n\\ No newline at end of file\n"},
						},
					},
				},
			}, compare)
		})
	})

	t.Run("Commit Metadata", func(t *testing.T) {
		t.Run("Message", func(t *testing.T) {
			// Left commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "t-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "Add file new-file\n\nThis adds the file new-file.").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "t-1")
			require.NoError(t, err)

			// Right commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "t-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "Add file new-file\n\nThis adds the file new-file.  It does useful things.").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "t-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: nil,
				MetadataDiff: MetadataDiff{
					CommitMessage: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffEqual, Text: "Add file new-file\n\nThis adds the file new-file."},
						{Type: diffmatchpatch.DiffInsert, Text: "  It does useful things."},
						{Type: diffmatchpatch.DiffEqual, Text: "\n"},
					},
				},
			}, compare)
		})

		t.Run("Author", func(t *testing.T) {
			// Left commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "u-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "--author", "Jack Black <jblack@example.com>", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "u-1")
			require.NoError(t, err)

			// Right commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "u-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "--author", "Jim Brown <jbrown@example.com>", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "u-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: nil,
				MetadataDiff: MetadataDiff{
					Author: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffEqual, Text: "J"},
						{Type: diffmatchpatch.DiffDelete, Text: "ack Black <jblack"},
						{Type: diffmatchpatch.DiffInsert, Text: "im Brown <jbrown"},
						{Type: diffmatchpatch.DiffEqual, Text: "@example.com>"},
					},
				},
			}, compare)
		})

		t.Run("Committer", func(t *testing.T) {
			// Left commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "v-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "Add file new-file").Run(&RunOpts{
				Dir: tmpDir,
				Env: []string{
					"GIT_COMMITTER_NAME=Jack Black",
					"GIT_COMMITTER_EMAIL=jblack@example.com",
				},
			}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "v-1")
			require.NoError(t, err)

			// Right commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "v-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "Add file new-file").Run(&RunOpts{
				Dir: tmpDir,
				Env: []string{
					"GIT_COMMITTER_NAME=Jim Brown",
					"GIT_COMMITTER_EMAIL=jbrown@example.com",
				},
			}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "v-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: nil,
				MetadataDiff: MetadataDiff{
					Committer: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffEqual, Text: "J"},
						{Type: diffmatchpatch.DiffDelete, Text: "ack Black <jblack"},
						{Type: diffmatchpatch.DiffInsert, Text: "im Brown <jbrown"},
						{Type: diffmatchpatch.DiffEqual, Text: "@example.com>"},
					},
				},
			}, compare)
		})
	})

	t.Run("Binary Content", func(t *testing.T) {
		t.Run("Only Left Binary", func(t *testing.T) {
			// Left commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "x-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "x-1")
			require.NoError(t, err)

			// Right commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "x-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "x-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: true,
							FilePath:  "new-file",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						RightChange:   optional.None[FileChangeHeader](),
						LeftBinarySHA: optional.Some[string]("df93f5f3f72487244976c34e85525cf445016566"),
					},
				},
			}, compare)
		})

		t.Run("Only Right Binary", func(t *testing.T) {
			// Left commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "y-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "--allow-empty", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "y-1")
			require.NoError(t, err)

			// Right commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "y-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "y-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: true,
							FilePath:  "new-file",
						},
						LeftChange: optional.None[FileChangeHeader](),
						RightChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						RightBinarySHA: optional.Some[string]("df93f5f3f72487244976c34e85525cf445016566"),
					},
				},
			}, compare)
		})

		t.Run("Binary != Binary", func(t *testing.T) {
			// Left commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "w-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "w-1")
			require.NoError(t, err)

			// Right commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "w-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}, 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "w-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: true,
							FilePath:  "new-file",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						RightChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						LeftBinarySHA:  optional.Some[string]("df93f5f3f72487244976c34e85525cf445016566"),
						RightBinarySHA: optional.Some[string]("dda0cda2b47e436461596eb807f111012033a541"),
					},
				},
			}, compare)
		})

		t.Run("Binary == Binary", func(t *testing.T) {
			// Left commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "z-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "z-1")
			require.NoError(t, err)

			// Right commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "z-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "z-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: nil,
			}, compare)
		})

		t.Run("Text != Binary", func(t *testing.T) {
			// Left commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "aa-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte("abcdef"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "aa-1")
			require.NoError(t, err)

			// Right commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "aa-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}, 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "aa-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: true,
							FilePath:  "new-file",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						RightChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffDelete, Text: "diff --git a/new-file b/new-file\nnew file mode 100644\nindex base..patch\n--- /dev/null\n+++ b/new-file\n@@ -0,0 +1 @@\n+abcdef\n\\ No newline at end of file\n"},
							{Type: diffmatchpatch.DiffInsert, Text: "Binary file w/ SHA dda0cda2b47e436461596eb807f111012033a541\n"},
						},
						RightBinarySHA: optional.Some[string]("dda0cda2b47e436461596eb807f111012033a541"),
					},
				},
			}, compare)
		})

		t.Run("Binary != Text", func(t *testing.T) {
			// Left commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "ab-1", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}, 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			leftCommit, err := GetFullCommitID(t.Context(), tmpDir, "ab-1")
			require.NoError(t, err)

			// Right commit:
			require.NoError(t, NewCommand(t.Context(), "switch", "-c", "ab-2", "main").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "new-file"), []byte("abcdef"), 0o600))
			require.NoError(t, NewCommand(t.Context(), "add", "new-file").Run(&RunOpts{Dir: tmpDir}))
			require.NoError(t, NewCommand(t.Context(), "commit", "-m", "Add file new-file").Run(&RunOpts{Dir: tmpDir}))
			rightCommit, err := GetFullCommitID(t.Context(), tmpDir, "ab-2")
			require.NoError(t, err)

			compare, err := gitRepo.PatchCompare(leftCommit, rightCommit)
			require.NoError(t, err)
			assert.Equal(t, &PatchCompare{
				FileChanges: []FileChange{
					{
						FileOriginalIdentity: FileOriginalIdentity{
							FileAdded: true,
							FilePath:  "new-file",
						},
						LeftChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						RightChange: optional.Some(FileChangeHeader{
							Kind:        FileChangeAdded,
							CurrentName: "new-file",
						}),
						Diff: []diffmatchpatch.Diff{
							{Type: diffmatchpatch.DiffDelete, Text: "Binary file w/ SHA dda0cda2b47e436461596eb807f111012033a541\n"},
							{Type: diffmatchpatch.DiffInsert, Text: "diff --git a/new-file b/new-file\nnew file mode 100644\nindex base..patch\n--- /dev/null\n+++ b/new-file\n@@ -0,0 +1 @@\n+abcdef\n\\ No newline at end of file\n"},
						},
						LeftBinarySHA: optional.Some[string]("dda0cda2b47e436461596eb807f111012033a541"),
					},
				},
			}, compare)
		})
	})
}

func TestHunkDiff(t *testing.T) {
	testCases := []struct {
		desc         string
		diff         []diffmatchpatch.Diff
		contextLines int
		hunk         []HunkedDiff
	}{
		{desc: "Empty", hunk: []HunkedDiff{}},
		{
			desc: "Equality",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffEqual, Text: "diff --git a/new-file b/new-file\nnew file mode 100644\nindex base..patch\n--- /dev/null\n+++ b/new-file\n@@ -0,0 +1 @@\n+abcdef\n\\ No newline at end of file\n"},
			},
			hunk: []HunkedDiff{},
		},
		{
			desc: "Hunk in Center 2",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffEqual, Text: "line 1\nline 2\nline 3\nline 4\nline 5\nline 6\nline 7\nline 8\nline 9\nline 10\n"},
				{Type: diffmatchpatch.DiffDelete, Text: "line"},
				{Type: diffmatchpatch.DiffInsert, Text: "ligne"},
				{Type: diffmatchpatch.DiffEqual, Text: " 11\nline 12\nline 13\nline 14\nline 15\nline 16\nline 17\nline 18\nline 19\nline 20\n"},
			},
			contextLines: 2,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffEqual, Text: "line 9\nline 10\n"},
						{Type: diffmatchpatch.DiffDelete, Text: "line"},
						{Type: diffmatchpatch.DiffInsert, Text: "ligne"},
						{Type: diffmatchpatch.DiffEqual, Text: " 11\nline 12\nline 13\n"},
					},
				},
			},
		},
		{
			desc: "Three nearby changes preserve both gaps",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffInsert, Text: "first\n"},
				{Type: diffmatchpatch.DiffEqual, Text: "a\n"},
				{Type: diffmatchpatch.DiffDelete, Text: "second\n"},
				{Type: diffmatchpatch.DiffEqual, Text: "b\nc\n"},
				{Type: diffmatchpatch.DiffInsert, Text: "third"},
			},
			contextLines: 2,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffInsert, Text: "first\n"},
						{Type: diffmatchpatch.DiffEqual, Text: "a\n"},
						{Type: diffmatchpatch.DiffDelete, Text: "second\n"},
						{Type: diffmatchpatch.DiffEqual, Text: "b\nc\n"},
						{Type: diffmatchpatch.DiffInsert, Text: "third"},
					},
				},
			},
		},
		{
			desc: "Partial changed line keeps prefix and suffix",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffEqual, Text: "omit\ncontext\nprefix"},
				{Type: diffmatchpatch.DiffInsert, Text: "change"},
				{Type: diffmatchpatch.DiffEqual, Text: "suffix\ncontext\nomit"},
			},
			contextLines: 1,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffEqual, Text: "context\nprefix"},
						{Type: diffmatchpatch.DiffInsert, Text: "change"},
						{Type: diffmatchpatch.DiffEqual, Text: "suffix\ncontext\n"},
					},
				},
			},
		},

		{
			desc: "Start of file",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffInsert, Text: "new\n"},
				{Type: diffmatchpatch.DiffEqual, Text: "a\nb\nc\n"},
			},
			contextLines: 2,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffInsert, Text: "new\n"},
						{Type: diffmatchpatch.DiffEqual, Text: "a\nb\n"},
					},
				},
			},
		},
		{
			desc: "End of file",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffEqual, Text: "a\nb\nc\n"},
				{Type: diffmatchpatch.DiffDelete, Text: "old"},
			},
			contextLines: 2,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffEqual, Text: "b\nc\n"},
						{Type: diffmatchpatch.DiffDelete, Text: "old"},
					},
				},
			},
		},
		{
			desc: "Short file without final newline",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffEqual, Text: "pre"},
				{Type: diffmatchpatch.DiffDelete, Text: "old"},
				{Type: diffmatchpatch.DiffInsert, Text: "new"},
				{Type: diffmatchpatch.DiffEqual, Text: "tail"},
			},
			contextLines: 3,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffEqual, Text: "pre"},
						{Type: diffmatchpatch.DiffDelete, Text: "old"},
						{Type: diffmatchpatch.DiffInsert, Text: "new"},
						{Type: diffmatchpatch.DiffEqual, Text: "tail"},
					},
				},
			},
		},
		{
			desc: "Final newline preserved",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffInsert, Text: "x"},
				{Type: diffmatchpatch.DiffEqual, Text: "\na\n"},
			},
			contextLines: 3,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffInsert, Text: "x"},
						{Type: diffmatchpatch.DiffEqual, Text: "\na\n"},
					},
				},
			},
		},
		{
			desc: "Zero context within line",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffEqual, Text: "skip\nprefix"},
				{Type: diffmatchpatch.DiffInsert, Text: "x"},
				{Type: diffmatchpatch.DiffEqual, Text: "suffix\nskip\n"},
			},
			contextLines: 0,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffEqual, Text: "prefix"},
						{Type: diffmatchpatch.DiffInsert, Text: "x"},
						{Type: diffmatchpatch.DiffEqual, Text: "suffix\n"},
					},
				},
			},
		},
		{
			desc: "Zero context at line boundary",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffEqual, Text: "a\n"},
				{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
				{Type: diffmatchpatch.DiffEqual, Text: "b\n"},
			},
			contextLines: 0,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
					},
				},
			},
		},
		{
			desc: "Gap of 1 lines",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
				{Type: diffmatchpatch.DiffEqual, Text: "0\n"},
				{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
			},
			contextLines: 2,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
						{Type: diffmatchpatch.DiffEqual, Text: "0\n"},
						{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
					},
				},
			},
		},
		{
			desc: "Gap of 2 lines",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
				{Type: diffmatchpatch.DiffEqual, Text: "0\n1\n"},
				{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
			},
			contextLines: 2,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
						{Type: diffmatchpatch.DiffEqual, Text: "0\n1\n"},
						{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
					},
				},
			},
		},
		{
			desc: "Gap of 3 lines",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
				{Type: diffmatchpatch.DiffEqual, Text: "0\n1\n2\n"},
				{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
			},
			contextLines: 2,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
						{Type: diffmatchpatch.DiffEqual, Text: "0\n1\n2\n"},
						{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
					},
				},
			},
		},
		{
			desc: "Gap of 4 lines",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
				{Type: diffmatchpatch.DiffEqual, Text: "0\n1\n2\n3\n"},
				{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
			},
			contextLines: 2,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
						{Type: diffmatchpatch.DiffEqual, Text: "0\n1\n2\n3\n"},
						{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
					},
				},
			},
		},
		{
			desc: "Gap of 5 lines",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
				{Type: diffmatchpatch.DiffEqual, Text: "0\n1\n2\n3\n4\n"},
				{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
			},
			contextLines: 2,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
						{Type: diffmatchpatch.DiffEqual, Text: "0\n1\n"},
					},
				},
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffEqual, Text: "3\n4\n"},
						{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
					},
				},
			},
		},
		{
			desc: "Gap of 6 lines",
			diff: []diffmatchpatch.Diff{
				{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
				{Type: diffmatchpatch.DiffEqual, Text: "0\n1\n2\n3\n4\n5\n"},
				{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
			},
			contextLines: 2,
			hunk: []HunkedDiff{
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffInsert, Text: "x\n"},
						{Type: diffmatchpatch.DiffEqual, Text: "0\n1\n"},
					},
				},
				{
					Diff: []diffmatchpatch.Diff{
						{Type: diffmatchpatch.DiffEqual, Text: "4\n5\n"},
						{Type: diffmatchpatch.DiffDelete, Text: "y\n"},
					},
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			assert.Equal(t, tc.hunk, HunkDiff(tc.diff, tc.contextLines))
		})
	}
}
