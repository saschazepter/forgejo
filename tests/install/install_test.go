// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"forgejo.org/modules/base"
	"forgejo.org/modules/process"
	"forgejo.org/modules/user"
	"forgejo.org/tests"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"
)

func TestMain(m *testing.M) {
	tests.DelegateToMainApp()
	os.Exit(m.Run())
}

func getAvailablePort(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())

	return strconv.Itoa(port)
}

func TestInstall(t *testing.T) {
	tmpdir := t.TempDir()
	port := getAvailablePort(t)

	// In order for templates and locale to be found, we write a minimal app.ini before starting the installer.
	projectRoot := base.SetupProjectRoot()
	require.NotEmpty(t, projectRoot)
	configPath := filepath.Join(tmpdir, "app.ini")
	config := fmt.Sprintf("[server]\nSTATIC_ROOT_PATH = %s\n", projectRoot)
	require.NoError(t, os.WriteFile(configPath, []byte(config), 0o600))

	subprocessContext, shutdownSubprocess := context.WithCancel(t.Context())

	var group errgroup.Group
	stdout := bytes.Buffer{}
	stderr := bytes.Buffer{}
	group.Go(func() error {
		cmd := tests.MainAppCommand(subprocessContext,
			"--work-path", tmpdir,
			"--config", configPath,
			"web",
			"--port", port,
		)
		process.SetupCancellableCommand(cmd) // when cancelling: terminate with SIGKILL, then SIGTERM

		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()

		if exitError, isExitError := err.(*exec.ExitError); isExitError && exitError.ExitCode() == 1 {
			// apparently how Forgejo shuts down when signaled, w/ exit code 1
			err = nil
		}
		if errors.Is(err, context.Canceled) {
			// expected on shutdown
			err = nil
		}
		if err != nil {
			t.Logf("subprocess stdout: %s", stdout.String())
			t.Logf("subprocess stderr: %s", stderr.String())
		}
		return err
	})

	shutdown := func(withError bool) {
		shutdownSubprocess()
		err := group.Wait()
		require.NoError(t, err)
		if withError {
			t.Logf("subprocess stdout: %s", stdout.String())
			t.Logf("subprocess stderr: %s", stderr.String())
		}
	}

	// GET / from the installer; give it time to startup:
	urlBase := fmt.Sprintf("http://127.0.0.1:%s", port)
	if !assert.EventuallyWithT(t, func(t *assert.CollectT) {
		resp, err := http.Get(urlBase + "/")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	}, 30*time.Second, 200*time.Millisecond, "failed to hit / on installer server") {
		shutdown(true)
		return
	}

	// POST to the installer to complete configuration:
	data := url.Values{}
	data.Set("app_name", "Forgejo")
	data.Set("app_slogan", "Beyond testing. We test more.")
	data.Set("app_url", fmt.Sprintf("http://localhost:%s/", port))
	data.Set("db_name", "forgejo")
	data.Set("db_path", path.Join(tmpdir, "data", "forgejo.db"))
	data.Set("db_type", "sqlite3")
	data.Set("db_user", "forgejo")
	data.Set("default_allow_create_organization", "on")
	data.Set("default_enable_timetracking", "on")
	data.Set("disable_gravatar", "on")
	data.Set("domain", "localhost")
	data.Set("http_port", port)
	data.Set("lfs_root_path", path.Join(tmpdir, "data", "lfs"))
	data.Set("log_root_path", path.Join(tmpdir, "data", "log"))
	data.Set("no_reply_address", "noreply.localhost")
	data.Set("offline_mode", "on")
	data.Set("password_algorithm", "pbkdf2_hi")
	data.Set("repo_root_path", path.Join(tmpdir, "data", "forgejo-repositories"))
	data.Set("run_user", user.CurrentUsername())
	data.Set("ssl_mode", "disable")
	resp, err := http.PostForm(urlBase+"/", data)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// Ensure HTML page coming back had no errors displayed:
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	require.NoError(t, err)
	errors := doc.Find(".flash-error")
	require.Equal(t, 0, errors.Length(), "Error text: %s", errors.Text())

	// Sanity check that config file was written:
	configOutput, err := os.ReadFile(configPath)
	require.NoError(t, err)
	assert.Contains(t, string(configOutput), "Beyond testing. We test more.")

	// Poll /user/login until server restart is complete
	if !assert.EventuallyWithT(t, func(t *assert.CollectT) {
		resp, err := http.Get(urlBase + "/user/login")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	}, 30*time.Second, 200*time.Millisecond, "failed to hit /user/login after POST to installer") {
		shutdown(true)
		return
	}

	// Testing completed, gracefully shutdown subprocess:
	shutdown(false)
}
