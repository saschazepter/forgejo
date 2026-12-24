// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"net/http"
	"testing"

	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	"forgejo.org/routers"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReverseProxyWebAuth(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	const (
		trustedNetwork = "192.0.2.0/24"
		proxyAddr      = "192.0.2.10:12345"
		username       = "user2"
	)
	trustedProxies := &setting.TrustedReverseProxy{}
	require.NoError(t, trustedProxies.AddTrustedNetwork(trustedNetwork))

	defer test.MockVariableValue(&setting.Service.EnableReverseProxyAuth, true)()
	defer test.MockVariableValue(&setting.ReverseProxyTrustedProxies, []string{trustedNetwork})()
	defer test.MockVariableValue(&setting.ReverseProxyTrustedProxiesTester, trustedProxies)()
	defer test.MockVariableValue(&testWebRoutes, routers.NormalRoutes())()

	for _, tc := range []struct {
		name     string
		peerAddr string
		username string
		signedIn bool
	}{
		{name: "trusted peer with identity header", peerAddr: proxyAddr, username: username, signedIn: true},
		{name: "trusted peer without identity header", peerAddr: proxyAddr},
		{name: "unix domain socket peer with identity header", peerAddr: "@", username: username, signedIn: true},
		{name: "untrusted peer with identity header", peerAddr: "203.0.113.10:12345", username: username},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := NewRequest(t, http.MethodGet, "/user/settings")
			req.RemoteAddr = tc.peerAddr
			if tc.username != "" {
				req.SetHeader(setting.ReverseProxyAuthUser, tc.username)
			}
			if tc.signedIn {
				MakeRequest(t, req, http.StatusOK)
			} else {
				resp := MakeRequest(t, req, http.StatusSeeOther)
				assert.Equal(t, setting.AppSubURL+"/user/login", resp.Result().Header.Get("Location"))
			}
		})
	}
}
