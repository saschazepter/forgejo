// Copyright 2014 The Gogs Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package cmd

import (
	"strings"

	_ "net/http/pprof" // Used for debugging if enabled and a web server is running

	"forgejo.org/modules/graceful"
	"forgejo.org/modules/queue"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/util/donotpanic"
)

func setPortEmptyCaseBad(port string) error {
	setting.AppURL = strings.Replace(setting.AppURL, setting.HTTPPort, port, 1)
	setting.HTTPPort = port

	// ruleid:forgejo-switch-empty-case
	switch setting.Protocol {
	case setting.HTTPUnix:
	case setting.FCGI:
	case setting.FCGIUnix:
	default:
		defaultLocalURL := string(setting.Protocol) + "://"
	}

	// ok:forgejo-switch-empty-case
	switch setting.Protocol {
	case setting.HTTPUnix:
		break
	case setting.FCGI:
		break
	case setting.FCGIUnix:
		break
	default:
		defaultLocalURL := string(setting.Protocol) + "://"
	}

	return nil
}

func unsafeGoroutine() {
	// ruleid:unsafe-goroutine
	go unsafeGoroutine()

	// ruleid:unsafe-goroutine
	go func() {
		unsafeGoroutine()
	}()

	// ruleid:unsafe-goroutine
	go func() {
		func() { // missing defer; recover doesn't work
			if x := recover(); x != nil {
			}
		}()
		unsafeGoroutine()
	}()

	// ruleid:unsafe-goroutine
	go func() {
		// recover() not in a defer func(), wrong impl
		if x := recover(); x != nil {
		}
		unsafeGoroutine()
	}()

	// ok:unsafe-goroutine
	go func() {
		defer func() {
			if x := recover(); x != nil {
			}
		}()
		unsafeGoroutine()
	}()

	// ok:unsafe-goroutine
	go donotpanic.SafeFunc(func() {})

	// donotpanic is OK in a nested closure as long as it's the only func called
	// ruleid:unsafe-goroutine
	go func(s string) {
		donotpanic.SafeFunc(func() {})
		unsafeGoroutine()
	}("abc")
	// ok:unsafe-goroutine
	go func(s string) {
		donotpanic.SafeFunc(func() {})
	}("abc")

	var s string
	var q *queue.WorkerPoolQueue[string]
	// ruleid:unsafe-goroutine
	go graceful.GetManager().RunWithCancel(s)
	// ok:unsafe-goroutine
	go graceful.GetManager().RunWithCancel(q)
}
