// Copyright 2015 The Gogs Authors. All rights reserved.
// Copyright 2025 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package git

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"forgejo.org/modules/util"
)

const (
	beginpgp = "\n-----BEGIN PGP SIGNATURE-----\n"
	endpgp   = "\n-----END PGP SIGNATURE-----"
	beginssh = "\n-----BEGIN SSH SIGNATURE-----\n"
	endssh   = "\n-----END SSH SIGNATURE-----"
)

// Tag represents a Git tag.
type Tag struct {
	Name      string
	ID        ObjectID
	Object    ObjectID // The id of this commit object
	Type      string
	Tagger    *Signature
	Message   string
	Signature *ObjectSignature
}

// Commit return the commit of the tag reference
func (tag *Tag) Commit(gitRepo *Repository) (*Commit, error) {
	return gitRepo.getCommit(tag.Object)
}

// Parse commit information from the (uncompressed) raw
// data from the commit object.
// \n\n separate headers from message
//
//revive:disable:indent-error-flow if blocks are being used for variable scoping
func parseTagData(objectFormat ObjectFormat, data []byte) (*Tag, error) {
	tag := new(Tag)
	tag.ID = objectFormat.EmptyObjectID()
	tag.Object = objectFormat.EmptyObjectID()
	tag.Tagger = &Signature{}
	// we now have the contents of the commit object. Let's investigate...

	nextline := 0

	getNextHeader := func() (reftype string, after []byte, err error) {
		eol := bytes.IndexByte(data[nextline:], '\n')
		if eol == 0 {
			err = io.EOF
			return reftype, after, err
		}
		line := data[nextline : nextline+eol]
		before, after, _ := bytes.Cut(line, []byte{' '})
		reftype = string(before)
		nextline += eol + 1
		return reftype, after, err
	}

	if refType, after, err := getNextHeader(); err != nil {
		return nil, fmt.Errorf("tag data unexpected error on required 'object' header: %w", err)
	} else if refType != "object" {
		return nil, fmt.Errorf("tag data had header %q, must be 'object'", refType)
	} else if id, err := NewIDFromString(string(after)); err != nil {
		return nil, err
	} else {
		tag.Object = id
	}

	if refType, after, err := getNextHeader(); err != nil {
		return nil, fmt.Errorf("tag data unexpected error on required 'type' header: %w", err)
	} else if refType != "type" {
		return nil, fmt.Errorf("tag data had header %q, must be 'type'", refType)
	} else {
		tag.Type = string(after)
	}

	if refType, _, err := getNextHeader(); err != nil {
		return nil, fmt.Errorf("tag data unexpected error on required 'tag' header: %w", err)
	} else if refType != "tag" {
		return nil, fmt.Errorf("tag data had header %q, must be 'tag'", refType)
	}

	if refType, after, err := getNextHeader(); err != nil && err != io.EOF {
		return nil, fmt.Errorf("tag data unexpected error on 'tagger' header: %w", err)
	} else if err == io.EOF || refType != "tagger" {
		// noop -- tagger is optional
	} else if refType == "tagger" {
		tag.Tagger = parseSignatureFromCommitLine(util.UnsafeBytesToString(after))
	}

	// Consume any other unparsed headers. Note, if we ever do anything with additional headers here, that "tagger"
	// above is optional; if it wasn't provided, the last `getNextHeader()` would have consumed one extra header.
	for {
		_, _, err := getNextHeader()
		if err == io.EOF {
			break
		}
	}
	tag.Message = string(data[nextline+1:])

	extractTagSignature := func(signatureBeginMark, signatureEndMark string) (bool, *ObjectSignature, string) {
		// With an empty tag message the signature opens the message, so the
		// newline the begin mark starts with is the one ending the headers.
		body := "\n" + tag.Message
		idx := strings.LastIndex(body, signatureBeginMark)
		if idx == -1 {
			return false, nil, ""
		}

		endSigIdx := strings.Index(body[idx:], signatureEndMark)
		if endSigIdx == -1 {
			return false, nil, ""
		}

		return true, &ObjectSignature{
			Signature: body[idx+1 : idx+endSigIdx+len(signatureEndMark)],
			Payload:   string(data[:bytes.LastIndex(data, []byte(signatureBeginMark))+1]),
		}, tag.Message[:idx]
	}

	// Try to find an OpenPGP signature
	found, sig, message := extractTagSignature(beginpgp, endpgp)
	if !found {
		// If not found, try an SSH one
		found, sig, message = extractTagSignature(beginssh, endssh)
	}
	// If either is found, update the tag Signature and Message
	if found {
		tag.Signature = sig
		tag.Message = message
	}

	return tag, nil
}
