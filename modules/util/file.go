// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPLv3-or-later

package util

import "os"

// Alternative to `os.WriteFile` which adds the O_EXCL flag, ensuring that the file specified does not already exist.
// Operates within a Root.
func CreateFileInRoot(root *os.Root, path string, data []byte, perm os.FileMode) error {
	// man 2 open:
	// Ensure that this call creates the file: O_EXCL: if this flag is
	// specified in conjunction with O_CREAT, and path already
	// exists, then open() fails with the error EEXIST.
	f, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err1 := f.Close(); err == nil {
		err = err1
	}
	return err
}
