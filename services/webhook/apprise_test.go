// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package webhook

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"forgejo.org/models/db"
	"forgejo.org/models/unittest"
	webhook_model "forgejo.org/models/webhook"
	"forgejo.org/modules/json"
	api "forgejo.org/modules/structs"
	webhook_module "forgejo.org/modules/webhook"
	"forgejo.org/services/forms"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApprisePayload(t *testing.T) {
	ac := appriseConvertor{}

	t.Run("Create", func(t *testing.T) {
		p := createTestPayload()

		pl, err := ac.Create(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] branch test created", pl.Title)
		assert.Equal(t, "http://localhost:3000/test/repo/src/test", pl.Body)
		assert.Equal(t, "info", pl.Type)
		assert.Equal(t, "markdown", pl.Format)
		assert.Empty(t, pl.Tag)
	})

	t.Run("TagAndType", func(t *testing.T) {
		pl, err := appriseConvertor{
			Tag:       "devops",
			EventType: webhook_module.HookEventWorkflowRunFailure,
		}.Create(createTestPayload())
		require.NoError(t, err)

		assert.Equal(t, "devops", pl.Tag)
		assert.Equal(t, "failure", pl.Type)
	})

	t.Run("Delete", func(t *testing.T) {
		p := deleteTestPayload()

		pl, err := ac.Delete(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] branch test deleted", pl.Title)
		assert.Equal(t, "http://localhost:3000/test/repo", pl.Body)
	})

	t.Run("Fork", func(t *testing.T) {
		p := forkTestPayload()

		pl, err := ac.Fork(p)
		require.NoError(t, err)

		assert.Equal(t, "test/repo2 is forked to test/repo", pl.Title)
		assert.Equal(t, "http://localhost:3000/test/repo", pl.Body)
	})

	t.Run("Push", func(t *testing.T) {
		p := pushTestPayload()

		pl, err := ac.Push(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo:test] 2 new commits", pl.Title)
		assert.Equal(t, "[2020558](http://localhost:3000/test/repo/commit/2020558fe2e34debb818a514715839cabd25e778): commit message - user1\n"+
			"[2020558](http://localhost:3000/test/repo/commit/2020558fe2e34debb818a514715839cabd25e778): commit message - user1\n\n"+
			"http://localhost:3000/test/repo/src/test", pl.Body)
	})

	t.Run("PushOneCommitWithCompareURL", func(t *testing.T) {
		p := pushTestPayload()
		p.TotalCommits = 1
		p.Commits = p.Commits[:1]
		p.CompareURL = "http://localhost:3000/test/repo/compare/abc...def"

		pl, err := ac.Push(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo:test] 1 new commit", pl.Title)
		assert.Equal(t, "[2020558](http://localhost:3000/test/repo/commit/2020558fe2e34debb818a514715839cabd25e778): commit message - user1\n\n"+
			"http://localhost:3000/test/repo/compare/abc...def", pl.Body)
	})

	t.Run("PushWithMultilineCommitMessage", func(t *testing.T) {
		p := pushTestMultilineCommitMessagePayload()

		pl, err := ac.Push(p)
		require.NoError(t, err)

		assert.Equal(t, "[2020558](http://localhost:3000/test/repo/commit/2020558fe2e34debb818a514715839cabd25e778): This is a commit summary ⚠️⚠️⚠️⚠️ containing 你好 ⚠️⚠️️ - user1\n"+
			"[2020558](http://localhost:3000/test/repo/commit/2020558fe2e34debb818a514715839cabd25e778): This is a commit summary ⚠️⚠️⚠️⚠️ containing 你好 ⚠️⚠️️ - user1\n\n"+
			"http://localhost:3000/test/repo/src/test", pl.Body)
	})

	t.Run("PushWithoutAuthorOrFullCommitID", func(t *testing.T) {
		p := pushTestPayload()
		p.TotalCommits = 1
		p.Commits = []*api.PayloadCommit{{ID: "abc", Message: "short id", URL: "http://localhost:3000/test/repo/commit/abc"}}

		pl, err := ac.Push(p)
		require.NoError(t, err)

		assert.Equal(t, "[abc](http://localhost:3000/test/repo/commit/abc): short id\n\nhttp://localhost:3000/test/repo/src/test", pl.Body)
	})

	t.Run("Issue", func(t *testing.T) {
		p := issueTestPayload()

		p.Action = api.HookIssueOpened
		pl, err := ac.Issue(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] Issue opened: #2 crash", pl.Title)
		assert.Equal(t, "issue body\n\nhttp://localhost:3000/test/repo/issues/2", pl.Body)

		p.Action = api.HookIssueClosed
		pl, err = ac.Issue(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] Issue closed: #2 crash", pl.Title)
		assert.Equal(t, "http://localhost:3000/test/repo/issues/2", pl.Body)
	})

	t.Run("IssueComment", func(t *testing.T) {
		p := issueCommentTestPayload()

		pl, err := ac.IssueComment(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] New comment on issue #2 crash", pl.Title)
		assert.Equal(t, "more info needed\n\nhttp://localhost:3000/test/repo/issues/2#issuecomment-4", pl.Body)
	})

	t.Run("PullRequest", func(t *testing.T) {
		p := pullRequestTestPayload()

		pl, err := ac.PullRequest(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] Pull request opened: #12 Fix bug", pl.Title)
		assert.Equal(t, "fixes bug #2\n\nhttp://localhost:3000/test/repo/pulls/12", pl.Body)
	})

	t.Run("PullRequestComment", func(t *testing.T) {
		p := pullRequestCommentTestPayload()

		pl, err := ac.IssueComment(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] New comment on pull request #12 Fix bug", pl.Title)
		assert.Equal(t, "changes requested\n\nhttp://localhost:3000/test/repo/pulls/12#issuecomment-4", pl.Body)
	})

	t.Run("Review", func(t *testing.T) {
		p := pullRequestTestPayload()
		p.Action = api.HookIssueReviewed

		pl, err := ac.Review(p, webhook_module.HookEventPullRequestReviewApproved)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] Pull request review approved: #12 Fix bug", pl.Title)
		assert.Equal(t, "good job\n\nhttp://localhost:3000/test/repo/pulls/12", pl.Body)

		_, err = ac.Review(p, webhook_module.HookEventPullRequestSync)
		require.Error(t, err)
	})

	t.Run("Repository", func(t *testing.T) {
		p := repositoryTestPayload()

		pl, err := ac.Repository(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] Repository created", pl.Title)
		assert.Equal(t, "http://localhost:3000/test/repo", pl.Body)

		// with nothing else to say, the title is sent as the body
		p.Action = api.HookRepoDeleted
		pl, err = ac.Repository(p)
		require.NoError(t, err)

		assert.Empty(t, pl.Title)
		assert.Equal(t, "[test/repo] Repository deleted", pl.Body)
	})

	t.Run("Package", func(t *testing.T) {
		p := packageTestPayload()

		pl, err := ac.Package(p)
		require.NoError(t, err)

		assert.Equal(t, "Package created: GiteaContainer:latest", pl.Title)
		assert.Equal(t, "http://localhost:3000/user1/-/packages/container/GiteaContainer/latest", pl.Body)
	})

	t.Run("Wiki", func(t *testing.T) {
		p := wikiTestPayload()

		p.Action = api.HookWikiCreated
		pl, err := ac.Wiki(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] New wiki page \"index\" (Wiki change comment)", pl.Title)
		assert.Equal(t, "Wiki change comment\n\nhttp://localhost:3000/test/repo/wiki/index", pl.Body)

		p.Action = api.HookWikiDeleted
		pl, err = ac.Wiki(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] Wiki page \"index\" deleted", pl.Title)
		assert.Equal(t, "http://localhost:3000/test/repo/wiki/index", pl.Body)
	})

	t.Run("Release", func(t *testing.T) {
		p := pullReleaseTestPayload()

		pl, err := ac.Release(p)
		require.NoError(t, err)

		assert.Equal(t, "[test/repo] Release created: v1.0", pl.Title)
		assert.Equal(t, "Note of first stable release\n\nhttp://localhost:3000/test/repo/releases/tag/v1.0", pl.Body)
	})

	t.Run("Action", func(t *testing.T) {
		p := ActionTestPayload()
		p.Action = api.HookActionFailure

		pl, err := ac.Action(p)
		require.NoError(t, err)

		assert.Equal(t, "Build release Action Failed in test/repo main", pl.Title)
		assert.Equal(t, "http://localhost:3000/test/repo/actions/runs/69", pl.Body)
	})

	t.Run("WorkflowRun", func(t *testing.T) {
		p := &api.WorkflowRunPayload{
			Action: api.HookNewWorkflowRunAttempt,
			Run: &api.ActionRun{
				Title:   "Update README.md",
				Status:  "failure",
				HTMLURL: "https://example.com/acme/test/actions/runs/197719",
				Repo:    &api.Repository{FullName: "acme/test"},
			},
		}

		pl, err := ac.WorkflowRun(p)
		require.NoError(t, err)

		assert.Equal(t, `[acme/test] Workflow run "Update README.md" has failed`, pl.Title)
		assert.Equal(t, "Repository: acme/test\nRun: Update README.md\n\nView details on https://example.com/acme/test/actions/runs/197719.", pl.Body)
	})

	t.Run("WorkflowJob", func(t *testing.T) {
		p := &api.WorkflowJobPayload{
			Action: api.HookNewWorkflowJobAttempt,
			Job: &api.ActionRunJob{
				Name:    "build-and-test",
				HTMLURL: "https://example.com/acme/test/actions/runs/196540/jobs/3/attempt/1",
				Status:  "success",
			},
			Run: &api.ActionRun{
				Title: "Update README.md",
				Repo:  &api.Repository{FullName: "acme/test"},
			},
		}

		pl, err := ac.WorkflowJob(p)
		require.NoError(t, err)

		assert.Equal(t, `[acme/test] Workflow job "build-and-test" has completed successfully`, pl.Title)
		assert.Equal(t, "Repository: acme/test\nRun: Update README.md\nJob: build-and-test\n\nView details on https://example.com/acme/test/actions/runs/196540/jobs/3/attempt/1.", pl.Body)
	})
}

func TestAppriseNotifyType(t *testing.T) {
	for event, expected := range map[webhook_module.HookEventType]string{
		webhook_module.HookEventPush:                 "info",
		webhook_module.HookEventIssues:               "info",
		webhook_module.HookEventActionRunFailure:     "failure",
		webhook_module.HookEventWorkflowRunFailure:   "failure",
		webhook_module.HookEventWorkflowJobFailure:   "failure",
		webhook_module.HookEventActionRunSuccess:     "success",
		webhook_module.HookEventWorkflowRunSuccess:   "success",
		webhook_module.HookEventWorkflowJobSuccess:   "success",
		webhook_module.HookEventWorkflowRunCancelled: "warning",
		webhook_module.HookEventWorkflowJobCancelled: "warning",
		webhook_module.HookEventWorkflowRunRunning:   "info",
	} {
		assert.Equal(t, expected, appriseNotifyType(event), "event %s", event)
	}
}

func TestAppriseUnmarshalForm(t *testing.T) {
	t.Run("ConfigKey", func(t *testing.T) {
		fields := appriseHandler{}.UnmarshalForm(func(form any) {
			f := form.(*appriseForm)
			f.PayloadURL = "https://example.com/apprise"
			f.ConfigKey = "my_key"
		})

		assert.Equal(t, "https://example.com/apprise", fields.URL)
		assert.Equal(t, http.MethodPost, fields.HTTPMethod)
		assert.Equal(t, webhook_model.ContentTypeJSON, fields.ContentType)
		assert.Empty(t, fields.AuthorizationHeader)
		assert.Equal(t, &AppriseMeta{
			ConfigKey: "my_key",
		}, fields.Metadata)
	})

	t.Run("TagAndLogin", func(t *testing.T) {
		fields := appriseHandler{}.UnmarshalForm(func(form any) {
			f := form.(*appriseForm)
			f.PayloadURL = "http://apprise:8000"
			f.ConfigKey = "my_key"
			f.Tag = " devops, admin "
			f.Username = " john "
			f.Password = "s3cr3t"
		})

		assert.Equal(t, "http://apprise:8000", fields.URL)
		// base64 of "john:s3cr3t"
		assert.Equal(t, "Basic am9objpzM2NyM3Q=", fields.AuthorizationHeader)
		assert.Equal(t, &AppriseMeta{
			ConfigKey: "my_key",
			Tag:       "devops, admin",
			Username:  "john",
			Password:  "s3cr3t",
		}, fields.Metadata)
	})

	t.Run("PasswordOnly", func(t *testing.T) {
		fields := appriseHandler{}.UnmarshalForm(func(form any) {
			f := form.(*appriseForm)
			f.PayloadURL = "http://apprise:8000"
			f.ConfigKey = "my_key"
			f.Password = "s3cr3t"
		})

		// base64 of ":s3cr3t"
		assert.Equal(t, "Basic OnMzY3IzdA==", fields.AuthorizationHeader)
	})

	t.Run("KeepsCoreSettings", func(t *testing.T) {
		fields := appriseHandler{}.UnmarshalForm(func(form any) {
			f := form.(*appriseForm)
			f.WebhookCoreForm = forms.WebhookCoreForm{Events: "push_only", Active: true, BranchFilter: "main"}
			f.PayloadURL = "http://apprise:8000"
			f.ConfigKey = "my_key"
		})

		assert.True(t, fields.Active)
		assert.True(t, fields.PushOnly())
		assert.Equal(t, "main", fields.BranchFilter)
	})
}

func TestAppriseMetadata(t *testing.T) {
	t.Run("Login", func(t *testing.T) {
		hook := &webhook_model.Webhook{
			Meta: `{"config_key":"my_key","tag":"devops"}`,
		}
		hook.SetHeaderAuthorization("Basic am9objpzM2NyM3Q=")

		assert.Equal(t, &AppriseMeta{
			ConfigKey: "my_key",
			Tag:       "devops",
			Username:  "john",
			Password:  "s3cr3t",
		}, appriseHandler{}.Metadata(hook))
	})

	t.Run("NoLogin", func(t *testing.T) {
		hook := &webhook_model.Webhook{Meta: `{"config_key":"my_key"}`}

		assert.Equal(t, &AppriseMeta{ConfigKey: "my_key"}, appriseHandler{}.Metadata(hook))
	})

	t.Run("BrokenLogin", func(t *testing.T) {
		hook := &webhook_model.Webhook{Meta: `{"config_key":"my_key"}`}
		hook.SetHeaderAuthorization("Basic not-base64!")

		assert.Equal(t, &AppriseMeta{ConfigKey: "my_key"}, appriseHandler{}.Metadata(hook))
	})

	t.Run("UndecryptableLogin", func(t *testing.T) {
		hook := &webhook_model.Webhook{
			Meta:                         `{"config_key":"my_key"}`,
			HeaderAuthorizationEncrypted: []byte("not encrypted"),
		}

		assert.Equal(t, &AppriseMeta{ConfigKey: "my_key"}, appriseHandler{}.Metadata(hook))
	})

	t.Run("BrokenMeta", func(t *testing.T) {
		hook := &webhook_model.Webhook{Meta: `not json`}

		assert.Equal(t, &AppriseMeta{}, appriseHandler{}.Metadata(hook))
	})

	t.Run("NoMeta", func(t *testing.T) {
		hook := &webhook_model.Webhook{}

		assert.Equal(t, &AppriseMeta{}, appriseHandler{}.Metadata(hook))
	})

	t.Run("LoginIsNotStored", func(t *testing.T) {
		meta, err := json.Marshal(&AppriseMeta{ConfigKey: "my_key", Username: "john", Password: "s3cr3t"})
		require.NoError(t, err)

		assert.NotContains(t, string(meta), "john")
		assert.NotContains(t, string(meta), "s3cr3t")
	})
}

func TestAppriseJSONPayload(t *testing.T) {
	p := pushTestPayload()
	data, err := p.JSONPayload()
	require.NoError(t, err)

	newRequest := func(t *testing.T, url, meta string, event webhook_module.HookEventType) (*http.Request, ApprisePayload, ApprisePayload) {
		t.Helper()
		hook := &webhook_model.Webhook{
			RepoID:     3,
			IsActive:   true,
			Type:       webhook_module.APPRISE,
			URL:        url,
			Meta:       meta,
			HTTPMethod: "POST",
		}
		task := &webhook_model.HookTask{
			HookID:         hook.ID,
			EventType:      event,
			PayloadContent: string(data),
			PayloadVersion: 2,
		}

		req, reqBody, err := appriseHandler{}.NewRequest(t.Context(), hook, task)
		require.NoError(t, err)
		require.NotNil(t, req)

		var sent ApprisePayload
		require.NoError(t, json.NewDecoder(req.Body).Decode(&sent))
		var recorded ApprisePayload
		require.NoError(t, json.Unmarshal(reqBody, &recorded))
		return req, sent, recorded
	}

	t.Run("Tag", func(t *testing.T) {
		req, sent, recorded := newRequest(t, "http://apprise:8000",
			`{"config_key":"my_key","tag":"devops, admin"}`,
			webhook_module.HookEventPush)

		assert.Equal(t, "POST", req.Method)
		// the notify path and Config ID are added to the server address
		assert.Equal(t, "http://apprise:8000/notify/my_key", req.URL.String())
		assert.Equal(t, "/notify/my_key", req.URL.RequestURI())
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))
		assert.Equal(t, "push", req.Header.Get("X-Forgejo-Event"))

		assert.Equal(t, "[test/repo:test] 2 new commits", sent.Title)
		assert.Equal(t, "info", sent.Type)
		assert.Equal(t, "markdown", sent.Format)
		assert.Equal(t, "devops, admin", sent.Tag)
		assert.Equal(t, sent, recorded)
	})

	t.Run("NoTag", func(t *testing.T) {
		_, sent, _ := newRequest(t, "http://apprise:8000",
			`{"config_key":"my_key"}`,
			webhook_module.HookEventPush)

		assert.Empty(t, sent.Tag)
	})

	t.Run("BasePath", func(t *testing.T) {
		for _, url := range []string{"https://example.com/apprise", "https://example.com/apprise/"} {
			req, _, _ := newRequest(t, url, `{"config_key":"my_key"}`, webhook_module.HookEventPush)

			assert.Equal(t, "https://example.com/apprise/notify/my_key", req.URL.String())
		}
	})

	t.Run("NotifyType", func(t *testing.T) {
		data, err = ActionTestPayload().JSONPayload()
		require.NoError(t, err)

		_, sent, _ := newRequest(t, "http://apprise:8000", `{"config_key":"my_key"}`,
			webhook_module.HookEventActionRunFailure)

		assert.Equal(t, "failure", sent.Type)
	})
}

func TestAppriseJSONPayloadErrors(t *testing.T) {
	data, err := pushTestPayload().JSONPayload()
	require.NoError(t, err)

	for name, x := range map[string]struct {
		meta  string
		event webhook_module.HookEventType
		data  string
	}{
		"NoMeta":           {"", webhook_module.HookEventPush, string(data)},
		"BrokenMeta":       {"not json", webhook_module.HookEventPush, string(data)},
		"BrokenPayload":    {`{}`, webhook_module.HookEventPush, "not json"},
		"UnsupportedEvent": {`{}`, webhook_module.HookEventSchedule, string(data)},
	} {
		t.Run(name, func(t *testing.T) {
			hook := &webhook_model.Webhook{
				Type: webhook_module.APPRISE,
				URL:  "http://apprise:8000",
				Meta: x.meta,
			}
			task := &webhook_model.HookTask{
				EventType:      x.event,
				PayloadContent: x.data,
				PayloadVersion: 2,
			}

			req, body, err := appriseHandler{}.NewRequest(t.Context(), hook, task)
			require.Error(t, err)
			assert.Nil(t, req)
			assert.Nil(t, body)
		})
	}
}

func TestAppriseDeliver(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	done := make(chan struct{}, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "/apprise/notify/my_key", r.URL.Path)
		assert.Equal(t, "Basic am9objpzM2NyM3Q=", r.Header.Get("Authorization"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var payload ApprisePayload
		require.NoError(t, json.Unmarshal(body, &payload))
		assert.Equal(t, "devops", payload.Tag)

		w.WriteHeader(http.StatusOK)
		done <- struct{}{}
	}))
	t.Cleanup(s.Close)

	data, err := pushTestPayload().JSONPayload()
	require.NoError(t, err)

	hook := &webhook_model.Webhook{
		RepoID:      3,
		URL:         s.URL + "/apprise",
		HTTPMethod:  http.MethodPost,
		ContentType: webhook_model.ContentTypeJSON,
		IsActive:    true,
		Type:        webhook_module.APPRISE,
		Meta:        `{"config_key":"my_key","tag":"devops"}`,
	}
	require.NoError(t, webhook_model.CreateWebhook(t.Context(), hook, "Basic am9objpzM2NyM3Q="))

	hookTask, err := webhook_model.CreateHookTask(db.DefaultContext, &webhook_model.HookTask{
		HookID:         hook.ID,
		EventType:      webhook_module.HookEventPush,
		PayloadContent: string(data),
		PayloadVersion: 2,
	})
	require.NoError(t, err)

	require.NoError(t, Deliver(t.Context(), hookTask))
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("waited to long for request to happen")
	}

	assert.True(t, hookTask.IsSucceed)
	// the login is not kept in the delivery history
	assert.Equal(t, "Basic ******", hookTask.RequestInfo.Headers["Authorization"])
}
