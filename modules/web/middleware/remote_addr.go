// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package middleware

import (
	"context"
	"net/http"

	"forgejo.org/modules/cache"
)

type originalRemoteAddrKeyType struct{}

func withOriginalRemoteAddr(ctx context.Context, addr string) context.Context {
	return context.WithValue(ctx, originalRemoteAddrKeyType{}, addr)
}

// Return the req.RemoteAddr that was captured by the CaptureOriginalRemoteAddr middleware, if present.
func OriginalRemoteAddr(ctx context.Context) (string, bool) {
	addr, ok := ctx.Value(originalRemoteAddrKeyType{}).(string)
	return addr, ok
}

// HTTP middleware which will capture req.RemoteAddr and store it for access by [OriginalRemoteAddr].
func CaptureOriginalRemoteAddr() func(h http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
			ctx := withOriginalRemoteAddr(req.Context(), req.RemoteAddr)
			next.ServeHTTP(resp, req.WithContext(cache.WithCacheContext(ctx)))
		})
	}
}
