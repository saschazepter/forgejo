// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package webhook

import (
	"context"
	"encoding/base64"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	webhook_model "forgejo.org/models/webhook"
	"forgejo.org/modules/base"
	"forgejo.org/modules/git"
	"forgejo.org/modules/json"
	"forgejo.org/modules/log"
	api "forgejo.org/modules/structs"
	"forgejo.org/modules/svg"
	"forgejo.org/modules/util"
	webhook_module "forgejo.org/modules/webhook"
	"forgejo.org/services/forms"
	"forgejo.org/services/webhook/shared"
)

type appriseHandler struct{}

func (appriseHandler) Available(webhook_module.Scope) bool { return true }
func (appriseHandler) Type() webhook_module.HookType       { return webhook_module.APPRISE }

func (appriseHandler) Icon(size int) template.HTML {
	return svg.RenderHTML("apprise", size, "img")
}

type appriseForm struct {
	forms.WebhookCoreForm
	PayloadURL string `binding:"Required;ValidUrl" locale:"webhooks.apprise.payload_url.label"`
	ConfigKey  string `binding:"Required;AlphaDash;MaxSize(128)" locale:"webhooks.apprise.config_key.label"`
	Tag        string
	Username   string
	Password   string
}

func (appriseHandler) UnmarshalForm(bind func(any)) forms.WebhookForm {
	var form appriseForm
	bind(&form)

	// The Apprise API server only needs a login when it asks for one
	form.Username = strings.TrimSpace(form.Username)
	if form.Username != "" || form.Password != "" {
		form.AuthorizationHeader = "Basic " + base64.StdEncoding.EncodeToString([]byte(form.Username+":"+form.Password))
	}

	return forms.WebhookForm{
		WebhookCoreForm: form.WebhookCoreForm,
		URL:             form.PayloadURL,
		ContentType:     webhook_model.ContentTypeJSON,
		Secret:          "",
		HTTPMethod:      http.MethodPost,
		Metadata: &AppriseMeta{
			ConfigKey: form.ConfigKey,
			Tag:       strings.TrimSpace(form.Tag),
			Username:  form.Username,
			Password:  form.Password,
		},
	}
}

type (
	// ApprisePayload is the notification sent to an Apprise API server
	ApprisePayload struct {
		Title  string `json:"title"`
		Body   string `json:"body"`
		Type   string `json:"type"`
		Format string `json:"format"`
		Tag    string `json:"tag,omitempty"`
	}

	// AppriseMeta contains the Apprise metadata
	AppriseMeta struct {
		ConfigKey string `json:"config_key"`
		Tag       string `json:"tag"`
		// The login is kept in the encrypted Authorization header only
		Username string `json:"-"`
		Password string `json:"-"`
	}
)

// Metadata returns Apprise metadata
func (appriseHandler) Metadata(w *webhook_model.Webhook) any {
	s := &AppriseMeta{}
	if err := json.Unmarshal([]byte(w.Meta), s); err != nil {
		log.Error("appriseHandler.Metadata(%d): %v", w.ID, err)
	}

	// Read the login back so the edit form keeps it
	authorization, err := w.HeaderAuthorization()
	if err != nil {
		log.Error("appriseHandler.Metadata(%d): %v", w.ID, err)
		return s
	}
	if encoded, ok := strings.CutPrefix(authorization, "Basic "); ok {
		if s.Username, s.Password, err = base.BasicAuthDecode(encoded); err != nil {
			log.Error("appriseHandler.Metadata(%d): %v", w.ID, err)
		}
	}
	return s
}

var apprisePayloadFormatter = webhookPayloadFormatter{
	linkFormatter: noneLinkFormatter,
	nameFormatter: noneNameFormatter,
	withRepoName:  true,
}

type appriseConvertor struct {
	Tag       string
	EventType webhook_module.HookEventType
}

var _ shared.PayloadConvertor[ApprisePayload] = appriseConvertor{}

// Create implements PayloadConvertor Create method
func (a appriseConvertor) Create(p *api.CreatePayload) (ApprisePayload, error) {
	refName := git.RefName(p.Ref).ShortName()
	title := fmt.Sprintf("[%s] %s %s created", p.Repo.FullName, p.RefType, refName)

	return a.createPayload(title, "", p.Repo.HTMLURL+"/src/"+util.PathEscapeSegments(refName)), nil
}

// Delete implements PayloadConvertor Delete method
func (a appriseConvertor) Delete(p *api.DeletePayload) (ApprisePayload, error) {
	refName := git.RefName(p.Ref).ShortName()
	title := fmt.Sprintf("[%s] %s %s deleted", p.Repo.FullName, p.RefType, refName)

	return a.createPayload(title, "", p.Repo.HTMLURL), nil
}

// Fork implements PayloadConvertor Fork method
func (a appriseConvertor) Fork(p *api.ForkPayload) (ApprisePayload, error) {
	title := fmt.Sprintf("%s is forked to %s", p.Forkee.FullName, p.Repo.FullName)

	return a.createPayload(title, "", p.Repo.HTMLURL), nil
}

// Push implements PayloadConvertor Push method
func (a appriseConvertor) Push(p *api.PushPayload) (ApprisePayload, error) {
	var (
		branchName = git.RefName(p.Ref).ShortName()
		commitDesc string
	)

	if p.TotalCommits == 1 {
		commitDesc = "1 new commit"
	} else {
		commitDesc = fmt.Sprintf("%d new commits", p.TotalCommits)
	}

	titleLink := p.CompareURL
	if titleLink == "" {
		titleLink = p.Repo.HTMLURL + "/src/" + util.PathEscapeSegments(branchName)
	}

	title := fmt.Sprintf("[%s:%s] %s", p.Repo.FullName, branchName, commitDesc)

	var text strings.Builder
	// for each commit, generate a new line text
	for i, commit := range p.Commits {
		var authorName string
		if commit.Author != nil {
			authorName = " - " + commit.Author.Name
		}
		message := strings.TrimRight(strings.SplitN(commit.Message, "\n", 2)[0], "\r")
		fmt.Fprintf(&text, "%s: %s%s", markdownLinkFormatter(commit.URL, base.TruncateString(commit.ID, 7)), message, authorName)
		// add linebreak to each commit but the last
		if i < len(p.Commits)-1 {
			text.WriteString("\n")
		}
	}

	return a.createPayload(title, text.String(), titleLink), nil
}

// Issue implements PayloadConvertor Issue method
func (a appriseConvertor) Issue(p *api.IssuePayload) (ApprisePayload, error) {
	title, _, text, _ := apprisePayloadFormatter.getIssuesPayloadInfo(p)

	return a.createPayload(title, text, p.Issue.HTMLURL), nil
}

// IssueComment implements PayloadConvertor IssueComment method
func (a appriseConvertor) IssueComment(p *api.IssueCommentPayload) (ApprisePayload, error) {
	title, _, _ := apprisePayloadFormatter.getIssueCommentPayloadInfo(p)

	return a.createPayload(title, p.Comment.Body, p.Comment.HTMLURL), nil
}

// PullRequest implements PayloadConvertor PullRequest method
func (a appriseConvertor) PullRequest(p *api.PullRequestPayload) (ApprisePayload, error) {
	title, _, text, _ := apprisePayloadFormatter.getPullRequestPayloadInfo(p)

	return a.createPayload(title, text, p.PullRequest.HTMLURL), nil
}

// Review implements PayloadConvertor Review method
func (a appriseConvertor) Review(p *api.PullRequestPayload, event webhook_module.HookEventType) (ApprisePayload, error) {
	var text, title string
	if p.Action == api.HookIssueReviewed {
		action, err := parseHookPullRequestEventType(event)
		if err != nil {
			return ApprisePayload{}, err
		}

		title = fmt.Sprintf("[%s] Pull request review %s: #%d %s", p.Repository.FullName, action, p.Index, p.PullRequest.Title)
		text = p.Review.Content
	}

	return a.createPayload(title, text, p.PullRequest.HTMLURL), nil
}

// Repository implements PayloadConvertor Repository method
func (a appriseConvertor) Repository(p *api.RepositoryPayload) (ApprisePayload, error) {
	var title, url string
	switch p.Action {
	case api.HookRepoCreated:
		title = fmt.Sprintf("[%s] Repository created", p.Repository.FullName)
		url = p.Repository.HTMLURL
	case api.HookRepoDeleted:
		title = fmt.Sprintf("[%s] Repository deleted", p.Repository.FullName)
	}

	return a.createPayload(title, "", url), nil
}

// Wiki implements PayloadConvertor Wiki method
func (a appriseConvertor) Wiki(p *api.WikiPayload) (ApprisePayload, error) {
	title, _, _ := apprisePayloadFormatter.getWikiPayloadInfo(p, true)
	htmlLink := p.Repository.HTMLURL + "/wiki/" + url.PathEscape(p.Page)

	var text string
	if p.Action != api.HookWikiDeleted {
		text = p.Comment
	}

	return a.createPayload(title, text, htmlLink), nil
}

// Release implements PayloadConvertor Release method
func (a appriseConvertor) Release(p *api.ReleasePayload) (ApprisePayload, error) {
	title, _ := apprisePayloadFormatter.getReleasePayloadInfo(p)

	return a.createPayload(title, p.Release.Note, p.Release.HTMLURL), nil
}

// Package implements PayloadConvertor Package method
func (a appriseConvertor) Package(p *api.PackagePayload) (ApprisePayload, error) {
	title, _ := apprisePayloadFormatter.getPackagePayloadInfo(p)

	return a.createPayload(title, "", p.Package.HTMLURL), nil
}

// Action implements PayloadConvertor Action method
func (a appriseConvertor) Action(p *api.ActionPayload) (ApprisePayload, error) {
	title, _ := apprisePayloadFormatter.getActionPayloadInfo(p)

	return a.createPayload(title, "", p.Run.HTMLURL), nil
}

// WorkflowRun implements PayloadConvertor WorkflowRun method
func (a appriseConvertor) WorkflowRun(p *api.WorkflowRunPayload) (ApprisePayload, error) {
	// the body already ends with a link to the run
	title, text, _ := apprisePayloadFormatter.getWorkflowRunPayloadInfo(p)

	return a.createPayload(title, text, ""), nil
}

// WorkflowJob implements PayloadConvertor WorkflowJob method
func (a appriseConvertor) WorkflowJob(p *api.WorkflowJobPayload) (ApprisePayload, error) {
	// the body already ends with a link to the job
	title, text, _ := apprisePayloadFormatter.getWorkflowJobPayloadInfo(p)

	return a.createPayload(title, text, ""), nil
}

func (a appriseConvertor) createPayload(title, text, link string) ApprisePayload {
	body := strings.TrimSpace(text)
	// the link is put on its own line, so every Apprise service can show it
	if link != "" {
		if body != "" {
			body += "\n\n"
		}
		body += link
	}

	// Apprise needs a body, so a lone title is sent as the body instead
	if body == "" {
		title, body = "", title
	}

	return ApprisePayload{
		Title:  title,
		Body:   body,
		Type:   appriseNotifyType(a.EventType),
		Format: "markdown",
		Tag:    a.Tag,
	}
}

// appriseNotifyType returns the Apprise notification type that matches the event.
func appriseNotifyType(event webhook_module.HookEventType) string {
	switch event {
	case webhook_module.HookEventActionRunFailure, webhook_module.HookEventWorkflowRunFailure, webhook_module.HookEventWorkflowJobFailure:
		return "failure"
	case webhook_module.HookEventActionRunSuccess, webhook_module.HookEventWorkflowRunSuccess, webhook_module.HookEventWorkflowJobSuccess:
		return "success"
	case webhook_module.HookEventWorkflowRunCancelled, webhook_module.HookEventWorkflowJobCancelled:
		return "warning"
	}
	return "info"
}

// NewRequest returns the request to the Apprise API server
func (appriseHandler) NewRequest(ctx context.Context, w *webhook_model.Webhook, t *webhook_model.HookTask) (*http.Request, []byte, error) {
	meta := &AppriseMeta{}
	if err := json.Unmarshal([]byte(w.Meta), meta); err != nil {
		return nil, nil, fmt.Errorf("appriseHandler.NewRequest meta json: %w", err)
	}

	ac := appriseConvertor{
		Tag:       meta.Tag,
		EventType: t.EventType,
	}
	payload, err := shared.NewPayload(ac, []byte(t.PayloadContent), t.EventType)
	if err != nil {
		return nil, nil, err
	}

	req, body, err := shared.NewJSONRequestWithPayload(payload, w, t, true)
	if err != nil {
		return nil, nil, err
	}
	// JoinPath gives a path without a leading slash when the address has none
	if req.URL.Path == "" {
		req.URL.Path = "/"
	}
	req.URL = req.URL.JoinPath("notify", meta.ConfigKey)

	return req, body, nil
}
