// Copyright 2022 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package webhook

// HookEventType is the type of a hook event
type HookEventType string

// Types of hook events
// update TestCreateWebhook in models/webhook/webhook_test.go when adding or changing values here
const (
	HookEventCreate                    HookEventType = "create"
	HookEventDelete                    HookEventType = "delete"
	HookEventFork                      HookEventType = "fork"
	HookEventPush                      HookEventType = "push"
	HookEventIssues                    HookEventType = "issues"
	HookEventIssueAssign               HookEventType = "issue_assign"
	HookEventIssueLabel                HookEventType = "issue_label"
	HookEventIssueMilestone            HookEventType = "issue_milestone"
	HookEventIssueComment              HookEventType = "issue_comment"
	HookEventPullRequest               HookEventType = "pull_request"
	HookEventPullRequestAssign         HookEventType = "pull_request_assign"
	HookEventPullRequestLabel          HookEventType = "pull_request_label"
	HookEventPullRequestMilestone      HookEventType = "pull_request_milestone"
	HookEventPullRequestComment        HookEventType = "pull_request_comment"
	HookEventPullRequestReviewApproved HookEventType = "pull_request_review_approved"
	HookEventPullRequestReviewRejected HookEventType = "pull_request_review_rejected"
	HookEventPullRequestReviewComment  HookEventType = "pull_request_review_comment"
	HookEventPullRequestSync           HookEventType = "pull_request_sync"
	HookEventPullRequestReviewRequest  HookEventType = "pull_request_review_request"
	HookEventWiki                      HookEventType = "wiki"
	HookEventRepository                HookEventType = "repository"
	HookEventRelease                   HookEventType = "release"
	HookEventPackage                   HookEventType = "package"
	HookEventSchedule                  HookEventType = "schedule"
	HookEventWorkflowDispatch          HookEventType = "workflow_dispatch"
	HookEventActionRunFailure          HookEventType = "action_run_failure"
	HookEventActionRunSuccess          HookEventType = "action_run_success"
	HookEventWorkflowRunBlocked        HookEventType = "workflow_run_blocked"
	HookEventWorkflowRunCancelled      HookEventType = "workflow_run_cancelled"
	HookEventWorkflowRunFailure        HookEventType = "workflow_run_failure"
	HookEventWorkflowRunRunning        HookEventType = "workflow_run_running"
	HookEventWorkflowRunSkipped        HookEventType = "workflow_run_skipped"
	HookEventWorkflowRunSuccess        HookEventType = "workflow_run_success"
	HookEventWorkflowRunWaiting        HookEventType = "workflow_run_waiting"
	HookEventWorkflowJobBlocked        HookEventType = "workflow_job_blocked"
	HookEventWorkflowJobCancelled      HookEventType = "workflow_job_cancelled"
	HookEventWorkflowJobFailure        HookEventType = "workflow_job_failure"
	HookEventWorkflowJobRunning        HookEventType = "workflow_job_running"
	HookEventWorkflowJobSkipped        HookEventType = "workflow_job_skipped"
	HookEventWorkflowJobSuccess        HookEventType = "workflow_job_success"
	HookEventWorkflowJobWaiting        HookEventType = "workflow_job_waiting"
)

// Event returns the HookEventType as an event string
func (h HookEventType) Event() string {
	switch h {
	case HookEventCreate:
		return "create"
	case HookEventDelete:
		return "delete"
	case HookEventFork:
		return "fork"
	case HookEventPush:
		return "push"
	case HookEventIssues, HookEventIssueAssign, HookEventIssueLabel, HookEventIssueMilestone:
		return "issues"
	case HookEventPullRequest, HookEventPullRequestAssign, HookEventPullRequestLabel, HookEventPullRequestMilestone,
		HookEventPullRequestSync, HookEventPullRequestReviewRequest:
		return "pull_request"
	case HookEventIssueComment, HookEventPullRequestComment:
		return "issue_comment"
	case HookEventPullRequestReviewApproved:
		return "pull_request_approved"
	case HookEventPullRequestReviewRejected:
		return "pull_request_rejected"
	case HookEventPullRequestReviewComment:
		return "pull_request_comment"
	case HookEventWiki:
		return "wiki"
	case HookEventRepository:
		return "repository"
	case HookEventRelease:
		return "release"
	case HookEventActionRunFailure:
		return "action_run_failure"
	case HookEventActionRunSuccess:
		return "action_run_success"
	case HookEventWorkflowRunBlocked:
		return "workflow_run_blocked"
	case HookEventWorkflowRunCancelled:
		return "workflow_run_cancelled"
	case HookEventWorkflowRunFailure:
		return "workflow_run_failure"
	case HookEventWorkflowRunRunning:
		return "workflow_run_running"
	case HookEventWorkflowRunSkipped:
		return "workflow_run_skipped"
	case HookEventWorkflowRunSuccess:
		return "workflow_run_success"
	case HookEventWorkflowRunWaiting:
		return "workflow_run_waiting"
	case HookEventWorkflowJobBlocked:
		return "workflow_job_blocked"
	case HookEventWorkflowJobCancelled:
		return "workflow_job_cancelled"
	case HookEventWorkflowJobFailure:
		return "workflow_job_failure"
	case HookEventWorkflowJobRunning:
		return "workflow_job_running"
	case HookEventWorkflowJobSkipped:
		return "workflow_job_skipped"
	case HookEventWorkflowJobSuccess:
		return "workflow_job_success"
	case HookEventWorkflowJobWaiting:
		return "workflow_job_waiting"
	}
	return ""
}

// HookType is the type of a webhook
type HookType = string

// Types of webhooks
const (
	FORGEJO          HookType = "forgejo"
	GITEA            HookType = "gitea"
	GOGS             HookType = "gogs"
	SLACK            HookType = "slack"
	DISCORD          HookType = "discord"
	DINGTALK         HookType = "dingtalk"
	TELEGRAM         HookType = "telegram"
	MSTEAMS          HookType = "msteams"
	FEISHU           HookType = "feishu"
	MATRIX           HookType = "matrix"
	WECHATWORK       HookType = "wechatwork"
	PACKAGIST        HookType = "packagist"
	SOURCEHUT_BUILDS HookType = "sourcehut_builds" //nolint:revive
	GIT_PAGES        HookType = "git_pages"        //nolint:revive
	APPRISE          HookType = "apprise"
)

// HookStatus is the status of a web hook
type HookStatus int

// Possible statuses of a web hook
const (
	HookStatusNone HookStatus = iota
	HookStatusSucceed
	HookStatusFail
)

// Scope for which a HookType is suitable
type Scope int

const (
	ScopeSystem Scope = iota
	ScopeUser
	ScopeRepo
)
