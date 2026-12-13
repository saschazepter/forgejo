// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package git

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"forgejo.org/modules/container"
	"forgejo.org/modules/log"
	"forgejo.org/modules/optional"
	"forgejo.org/modules/util/donotpanic"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// Output from comparing two commits.
type PatchCompare struct {
	// Commit-level differences.
	MetadataDiff MetadataDiff
	// File-level differences.
	FileChanges []FileChange
}

type MetadataDiff struct {
	Author        []diffmatchpatch.Diff // may be nil, representing no change
	Committer     []diffmatchpatch.Diff // may be nil, representing no change
	CommitMessage []diffmatchpatch.Diff // may be nil, representing no change
}

// FileOriginalIdentity represents how we'll group together modifications to files.  Two commits can have modifications
// to the same file, but modifications of a different type; for example, one commit deletes file-a, and the other commit
// modifies its contents.  The modification kind is omitted to account for this.  The original source file being
// modified is the key used, unless it's a new file.
type FileOriginalIdentity struct {
	FileAdded bool
	FilePath  string
}

type FileChangeKind string

const (
	FileChangeModified FileChangeKind = "M"
	FileChangeAdded    FileChangeKind = "A"
	FileChangeDeleted  FileChangeKind = "D"
	FileChangeRenamed  FileChangeKind = "R"
)

// Commit contains a change to a file, modifying it, adding it, deleting it, or removing it.  This structure represents
// what kind of modification occurred to a single file in the commit.
type FileChangeHeader struct {
	Kind         FileChangeKind
	PreviousName string // absent in FileChangeModified, FileChangeAdded
	CurrentName  string // absent in FileChangeDeleted
}

// Full record of what difference occurred between two commits, to the same file.
type FileChange struct {
	// The file that was modified:
	FileOriginalIdentity

	LeftChange  optional.Option[FileChangeHeader] // modification in left commit; may be None if modification wasn't present
	RightChange optional.Option[FileChangeHeader] // modification in right commit; may be None if modification wasn't present
	Diff        []diffmatchpatch.Diff             // diff of the patch to the file; may be nil for deleted files, or binary files

	// If present, it indicates that the patch for this file was "Binary files a and b differ", not a patch.  The SHA
	// types represented will be the file contents, and will be in the repo's object format (SHA1 or SHA256).  Left,
	// Right, or Neither can be provided, depending on whether zero, one, or both of the patches indicated the file was
	// binary content.  If either are populated, then the Diff field will be nil.
	LeftBinarySHA  optional.Option[string]
	RightBinarySHA optional.Option[string]
}

// Compares the contents of two commits and returns a structure representing their differences.  Typically used after
// `range-diff` has identified that the two commits are similar or related.
//
// PatchCompare works by listing all the files that are modified in both commits, and then comparing the set of
// modifications.  If a file is modified in the same way in both commits (for example, being deleted), then it will be
// omitted from the output.  If a file is modified only in one commit or the other, then it will be treated as a
// difference between the commits.
//
// When both commits modify the same file in roughly the same way, the patches for those files are compared and a diff
// of the diff is generated.  If the patches are identical, the file is omitted from the output.
func (repo *Repository) PatchCompare(leftCommitID, rightCommitID string) (*PatchCompare, error) {
	metadataDiff, err := repo.patchMetadataCompare(leftCommitID, rightCommitID)
	if err != nil {
		return nil, fmt.Errorf("failed to compare patch metadata: %w", err)
	}
	retval := PatchCompare{
		MetadataDiff: *metadataDiff,
	}

	leftChangeSet, err := repo.commitFileChanges(leftCommitID)
	if err != nil {
		return nil, fmt.Errorf("failed to get changes from commit %s: %w", leftCommitID, err)
	}
	rightChangeSet, err := repo.commitFileChanges(rightCommitID)
	if err != nil {
		return nil, fmt.Errorf("failed to get changes from commit %s: %w", rightCommitID, err)
	}

	// Collapse the FileChangeHeader into the existing file that was modified (or new file added), so that different
	// modification types occurring against the same file can be collapsed into the same diff line:
	leftChanges := mapFileChangeIdentity(leftChangeSet)
	rightChanges := mapFileChangeIdentity(rightChangeSet)

	for leftChangeIdentity, leftChange := range leftChanges {
		rightChange, rightChangePresent := rightChanges[leftChangeIdentity]
		if !rightChangePresent {
			// leftChange is a change that is no longer present in the commit
			var diff []diffmatchpatch.Diff
			var binarySHA optional.Option[string]
			if leftChange.Kind != FileChangeDeleted {
				leftPatch, err := repo.commitRawPatchForFile(leftCommitID, leftChange)
				if err != nil {
					return nil, fmt.Errorf("failed to get commit for file change %#v: %w", leftChange, err)
				}
				leftBinary, err := detectBinaryChange(leftPatch)
				if err != nil {
					return nil, fmt.Errorf("failed to detect binary patch for file change %#v: %w", leftChange, err)
				} else if has, _ := leftBinary.Get(); has {
					binarySHA = leftBinary
				} else {
					diff = patchDiff(leftPatch, "")
				}
			}
			retval.FileChanges = append(retval.FileChanges, FileChange{
				FileOriginalIdentity: leftChangeIdentity,
				LeftChange:           optional.Some(leftChange),
				Diff:                 diff,
				LeftBinarySHA:        binarySHA,
			})
			continue
		}

		// Remove leftChange from the right set so that rightChanges is left with only the changes in the right set
		delete(rightChanges, leftChangeIdentity)

		if leftChange.Kind == FileChangeDeleted && rightChange.Kind == FileChangeDeleted {
			// Both commits deleted the file.  Doesn't seem like it should matter what the file content was, then; we
			// can skip this and consider it to have no difference between left & right.
			continue
		}

		// If only one-side deleted the file, avoid fetching the patch for the side that deleted it and just return the
		// other side as completely different.
		if leftChange.Kind == FileChangeDeleted {
			rightPatch, err := repo.commitRawPatchForFile(rightCommitID, rightChange)
			if err != nil {
				return nil, fmt.Errorf("failed to get commit for file change %#v: %w", rightChange, err)
			}
			retval.FileChanges = append(retval.FileChanges, FileChange{
				FileOriginalIdentity: leftChangeIdentity,
				LeftChange:           optional.Some(leftChange),
				RightChange:          optional.Some(rightChange),
				Diff:                 patchDiff("", rightPatch),
			})
			continue
		} else if rightChange.Kind == FileChangeDeleted {
			leftPatch, err := repo.commitRawPatchForFile(leftCommitID, leftChange)
			if err != nil {
				return nil, fmt.Errorf("failed to get commit for file change %#v: %w", leftChange, err)
			}
			retval.FileChanges = append(retval.FileChanges, FileChange{
				FileOriginalIdentity: leftChangeIdentity,
				LeftChange:           optional.Some(leftChange),
				RightChange:          optional.Some(rightChange),
				Diff:                 patchDiff(leftPatch, ""),
			})
			continue
		}

		leftPatch, err := repo.commitRawPatchForFile(leftCommitID, leftChange)
		if err != nil {
			return nil, fmt.Errorf("failed to get commit for file change %#v: %w", leftChange, err)
		}
		rightPatch, err := repo.commitRawPatchForFile(rightCommitID, rightChange)
		if err != nil {
			return nil, fmt.Errorf("failed to get commit for file change %#v: %w", rightChange, err)
		}

		var leftBinarySHA, rightBinarySHA optional.Option[string]
		var diff []diffmatchpatch.Diff

		maybeLeftBinarySHA, err := detectBinaryChange(leftPatch)
		if err != nil {
			return nil, fmt.Errorf("failed to detect binary patch for file change %#v: %w", rightChange, err)
		} else if has, _ := maybeLeftBinarySHA.Get(); has {
			leftBinarySHA = maybeLeftBinarySHA
		}
		maybeRightBinarySHA, err := detectBinaryChange(rightPatch)
		if err != nil {
			return nil, fmt.Errorf("failed to detect binary patch for file change %#v: %w", rightChange, err)
		} else if has, _ := maybeRightBinarySHA.Get(); has {
			rightBinarySHA = maybeRightBinarySHA
		}

		leftHas, leftSHA := leftBinarySHA.Get()
		rightHas, rightSHA := rightBinarySHA.Get()
		if leftHas && rightHas {
			if leftSHA == rightSHA {
				// The two modifications to binary files have the same content hash; omit from the diff.
				continue
			}
		} else if leftHas, leftSHA := leftBinarySHA.Get(); leftHas {
			diff = patchDiff(fmt.Sprintf("Binary file w/ SHA %s\n", leftSHA), rightPatch)
		} else if rightHas, rightSHA := rightBinarySHA.Get(); rightHas {
			diff = patchDiff(leftPatch, fmt.Sprintf("Binary file w/ SHA %s\n", rightSHA))
		} else {
			diff = patchDiff(leftPatch, rightPatch)
			if len(diff) == 1 && diff[0].Type == diffmatchpatch.DiffEqual {
				// The two modifications to text files have no relevant changes; omit from the diff
				continue
			}
		}

		retval.FileChanges = append(retval.FileChanges, FileChange{
			FileOriginalIdentity: leftChangeIdentity,
			LeftChange:           optional.Some(leftChange),
			RightChange:          optional.Some(rightChange),
			Diff:                 diff,
			LeftBinarySHA:        leftBinarySHA,
			RightBinarySHA:       rightBinarySHA,
		})
	}
	for rightChangeIdentity, rightChange := range rightChanges {
		// rightChange is a change that wasn't previously present in the commit
		var diff []diffmatchpatch.Diff
		var binarySHA optional.Option[string]
		if rightChange.Kind != FileChangeDeleted {
			rightPatch, err := repo.commitRawPatchForFile(rightCommitID, rightChange)
			if err != nil {
				return nil, fmt.Errorf("failed to get commit for file change %#v: %w", rightChange, err)
			}
			rightBinary, err := detectBinaryChange(rightPatch)
			if err != nil {
				return nil, fmt.Errorf("failed to detect binary patch for file change %#v: %w", rightChange, err)
			} else if has, _ := rightBinary.Get(); has {
				binarySHA = rightBinary
			} else {
				diff = patchDiff("", rightPatch)
			}
		}
		retval.FileChanges = append(retval.FileChanges, FileChange{
			FileOriginalIdentity: rightChangeIdentity,
			RightChange:          optional.Some(rightChange),
			Diff:                 diff,
			RightBinarySHA:       binarySHA,
		})
	}

	return &retval, nil
}

func (repo *Repository) patchMetadataCompare(leftCommitID, rightCommitID string) (*MetadataDiff, error) {
	var retval MetadataDiff

	leftCommit, err := repo.GetCommit(leftCommitID)
	if err != nil {
		return nil, fmt.Errorf("failed to get left commit %s: %w", leftCommitID, err)
	}
	rightCommit, err := repo.GetCommit(rightCommitID)
	if err != nil {
		return nil, fmt.Errorf("failed to get right commit %s: %w", rightCommitID, err)
	}

	retval.Author = stringDiff(leftCommit.Author.String(), rightCommit.Author.String())
	if len(retval.Author) == 1 && retval.Author[0].Type == diffmatchpatch.DiffEqual {
		retval.Author = nil // omit diff with zero changes
	}

	retval.Committer = stringDiff(leftCommit.Committer.String(), rightCommit.Committer.String())
	if len(retval.Committer) == 1 && retval.Committer[0].Type == diffmatchpatch.DiffEqual {
		retval.Committer = nil // omit diff with zero changes
	}

	retval.CommitMessage = stringDiff(leftCommit.CommitMessage, rightCommit.CommitMessage)
	if len(retval.CommitMessage) == 1 && retval.CommitMessage[0].Type == diffmatchpatch.DiffEqual {
		retval.CommitMessage = nil // omit diff with zero changes
	}

	return &retval, nil
}

func mapFileChangeIdentity(changeSet container.Set[FileChangeHeader]) map[FileOriginalIdentity]FileChangeHeader {
	changes := make(map[FileOriginalIdentity]FileChangeHeader, len(changeSet))
	for change := range changeSet.Seq() {
		var identity FileOriginalIdentity
		switch change.Kind {
		case FileChangeAdded:
			identity.FileAdded = true
			identity.FilePath = change.CurrentName
		case FileChangeDeleted, FileChangeRenamed:
			identity.FilePath = change.PreviousName
		case FileChangeModified:
			identity.FilePath = change.CurrentName
		}
		changes[identity] = change
	}
	return changes
}

func parseCommitFileChanges(fileChanges *container.Set[FileChangeHeader], stdout io.Reader) {
	rd := bufio.NewReader(stdout)
	for {
		change := FileChangeHeader{}

		changeType, err := rd.ReadString('\x00')
		if err != nil {
			if err != io.EOF {
				log.Error("Unexpected error whilst reading from git log --name-status. Error: %v", err)
			}
			return
		}
		change.Kind = FileChangeKind(changeType[0])

		switch change.Kind {
		case FileChangeDeleted, FileChangeRenamed:
			previousName, err := rd.ReadString('\x00')
			if err != nil {
				if err != io.EOF {
					log.Error("Unexpected error whilst reading from git log --name-status. Error: %v", err)
				}
				return
			}
			change.PreviousName = strings.TrimSuffix(previousName, "\x00")
		}

		switch change.Kind {
		case FileChangeAdded, FileChangeModified, FileChangeRenamed:
			currentName, err := rd.ReadString('\x00')
			if err != nil {
				if err != io.EOF {
					log.Error("Unexpected error whilst reading from git log --name-status. Error: %v", err)
				}
				return
			}
			change.CurrentName = strings.TrimSuffix(currentName, "\x00")
		}

		fileChanges.Add(change)
	}
}

// Similar to GetCommitFileRenames, but without the filter to rename operations.
func (repo *Repository) commitFileChanges(commitID string) (container.Set[FileChangeHeader], error) {
	retval := container.SetOf[FileChangeHeader]()
	stdout, w := io.Pipe()
	done := make(chan struct{})
	go donotpanic.SafeFunc(func() {
		parseCommitFileChanges(&retval, stdout)
		close(done)
	})

	stderr := new(bytes.Buffer)
	err := NewCommand(repo.Ctx, "show", "--name-status", "--format=", "-z").AddDynamicArguments(commitID).Run(&RunOpts{
		Dir:    repo.Path,
		Stdout: w,
		Stderr: stderr,
	})
	w.Close() // Close writer to exit parsing goroutine
	if err != nil {
		return nil, ConcatenateError(err, stderr.String())
	}
	<-done
	return retval, nil
}

// Similar to GetRawDiff, but supports file renames, and a simpler set of options
func (repo *Repository) commitRawPatchForFile(commitID string, file FileChangeHeader) (string, error) {
	cmd := NewCommand(repo.Ctx, "show", "--full-index", "--format=").AddDynamicArguments(commitID)
	switch file.Kind {
	case FileChangeModified, FileChangeAdded:
		cmd.AddDashesAndList(file.CurrentName)
	case FileChangeRenamed:
		cmd.AddDashesAndList(file.PreviousName, file.CurrentName)
	case FileChangeDeleted:
		// (could be supported, but shouldn't be necessary for PatchCompare)
		return "", errors.New("commitRawPatchForFile shouldn't be invoked on deleted files")
	}
	stdout := new(bytes.Buffer)
	stderr := new(bytes.Buffer)
	err := cmd.Run(&RunOpts{
		Dir:    repo.Path,
		Stdout: stdout,
		Stderr: stderr,
	})
	if err != nil {
		return "", ConcatenateError(err, stderr.String())
	}
	return stdout.String(), nil
}

// Matches lines in a patch that indicate the source and target commits: index 0000000..01f02e3.  The leading & trailing
// `\n` are important because this text could appear within a patch, but it would have to have a space-prefix at the
// start of a line.  Current file type is included optionally.
var indexLineRegex = regexp.MustCompile(`\nindex ([0-9a-f]*)\.\.([0-9a-f]*)( [0-9]+)?\n`)

// Matches lines in a patch that indicates how similar two files are when renamed.  Leading & trailing `\n` prevent it
// from matching the interior contents of a patch.
var similarityIndexLineRegex = regexp.MustCompile(`\nsimilarity index [0-9]+%\n`)

// Matches "Binary files ... and ... differ".  Leading & trailing `\n` prevent it from matching the interior contents of
// a patch.
var binaryFiles = regexp.MustCompile(`\nBinary files [^\n]* and [^\n]* differ\n`)

// Remove uninteresting changes from a patch.
func normalizeRawPatch(patch string) string {
	// Normalize the `index 0000000..01f02e3` line from the patches, always different but irrelevant.  Keep the file
	// mode at the end if it's present.
	patch = indexLineRegex.ReplaceAllString(patch, "\nindex base..patch${3}\n")
	// Remove "similarity index" lines which aren't relevant output to see in the patch diff.
	patch = similarityIndexLineRegex.ReplaceAllString(patch, "\n")
	return patch
}

func patchDiff(leftPatch, rightPatch string) []diffmatchpatch.Diff {
	// Normalize things that are always different in patches, but aren't relevant to diff:
	leftPatch = normalizeRawPatch(leftPatch)
	rightPatch = normalizeRawPatch(rightPatch)

	// Code diffs seem to read easier with line-by-line comparison, so DiffLinesToRunes & DiffCharsToLines are used to
	// convert into and out-of lines and diffed that way.  Otherwise common symbols in code (like $) can end up with
	// large multi-line diffs between them and the next time that they appear in semi-unrelated code.  None of the
	// DiffCleanup(*) routines are run on the lines, which allows equal lines-of-code in changed segments to avoid being
	// swept into the ins/del sections.
	//
	// Occasionally a small change to a patch may be easier to understand with a precise diff -- like renaming a
	// variable -- showing the changes within the line.  Future: Offer both capabilities as options?
	dmp := diffmatchpatch.New()
	runes1, runes2, lineArray := dmp.DiffLinesToRunes(leftPatch, rightPatch)
	diff := dmp.DiffMainRunes(runes1, runes2, false)
	diff = dmp.DiffCharsToLines(diff, lineArray)
	return diff
}

func stringDiff(left, right string) []diffmatchpatch.Diff {
	dmp := diffmatchpatch.New()
	diff := dmp.DiffMain(left, right, false) // for smaller strings, checklines=false has exact precision
	diff = dmp.DiffCleanupSemantic(diff)
	diff = dmp.DiffCleanupEfficiency(diff)
	return diff
}

func detectBinaryChange(patch string) (optional.Option[string], error) {
	if !binaryFiles.MatchString(patch) {
		return optional.None[string](), nil
	}

	matches := indexLineRegex.FindAllStringSubmatch(patch, 1)
	if len(matches) != 1 {
		return optional.None[string](), errors.New("expected to find 'index...' line in binary file patch, but was unable to match")
	}

	return optional.Some(matches[0][2]), nil
}

// A single hunk of a diff.  When two patches to a file are compared, the patches may have a high degree of similiarity
// resulting in diff entries with a large stretch of equality.  To present a more succinct diff to the end-user, the
// equality sections can be removed and the difference sections put into smaller hunks.  In the future more information
// may be added such as the location within the patches, but currently this just contains subsets of the diff.
type HunkedDiff struct {
	Diff []diffmatchpatch.Diff
}

// HunkDiff keeps contextLines complete unchanged lines on either side of a change, but omits all the other unchanged
// links, splitting a diff into the relevant sections for review.  Context that overlaps or touches is combined into one
// hunk.
func HunkDiff(diff []diffmatchpatch.Diff, contextLines int) []HunkedDiff {
	contextLines = max(0, contextLines)
	// Return byte offsets into the original text so that partial lines and the presence or absence of a final newline
	// are preserved exactly.
	backStart := func(text string) int {
		lines := 0
		for i := len(text) - 1; i >= 0; i-- {
			if text[i] == '\n' {
				lines++
				if lines > contextLines {
					return i + 1
				}
			}
		}
		return 0
	}
	forwardEnd := func(text string, atLineStart bool) int {
		lines := contextLines
		if !atLineStart {
			lines++ // Finish the changed line before counting context.
		}
		if lines == 0 {
			return 0
		}
		for i := range len(text) {
			if text[i] == '\n' {
				lines--
				if lines == 0 {
					return i + 1
				}
			}
		}
		return len(text)
	}

	retval := []HunkedDiff{}
	var hunk HunkedDiff
	appendEqual := func(text string) {
		if text != "" {
			hunk.Diff = append(hunk.Diff, diffmatchpatch.Diff{Type: diffmatchpatch.DiffEqual, Text: text})
		}
	}
	for i, d := range diff {
		if d.Type != diffmatchpatch.DiffEqual {
			hunk.Diff = append(hunk.Diff, d)
			continue
		}
		if len(hunk.Diff) == 0 {
			if i+1 < len(diff) {
				appendEqual(d.Text[backStart(d.Text):])
			}
			continue
		}
		end := forwardEnd(d.Text, strings.HasSuffix(diff[i-1].Text, "\n"))
		start := backStart(d.Text)
		if i+1 < len(diff) && end >= start {
			appendEqual(d.Text)
			continue
		}
		appendEqual(d.Text[:end])
		retval = append(retval, hunk)
		hunk = HunkedDiff{}
		if i+1 < len(diff) {
			appendEqual(d.Text[start:])
		}
	}
	if len(hunk.Diff) != 0 {
		retval = append(retval, hunk)
	}
	return retval
}
