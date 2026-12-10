// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package private

import (
	"net/http"

	repo_model "forgejo.org/models/repo"
	"forgejo.org/modules/log"
	"forgejo.org/modules/private"
	"forgejo.org/modules/web"
	"forgejo.org/services/agit"
	app_context "forgejo.org/services/context"
)

// HookProcReceive proc-receive hook - only handles agit Proc-Receive requests at present
func HookProcReceive(ctx *app_context.PrivateContext) {
	opts := web.GetForm(ctx).(*private.HookOptions)

	// Pushes to owner/repo.wiki.git could trigger proc-receive if the references match any of the configured
	// receive.procReceiveRefs.  Nothing in proc-receive is relevant for wiki repos.  Skip the agit/PR implementation
	// and return fall-through for all the refs, allowing git's standard receive-pack handle it.
	if opts.IsWiki {
		results := make([]private.HookProcReceiveRefResult, 0, len(opts.OldCommitIDs))
		for i := range opts.OldCommitIDs {
			results = append(results, private.HookProcReceiveRefResult{
				OriginalRef:  opts.RefFullNames[i],
				IsNotMatched: true, // triggers fall-through
			})
		}
		ctx.JSON(http.StatusOK, private.HookProcReceiveResult{
			Results: results,
		})
		return
	}

	results, err := agit.ProcReceive(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, opts)
	if err != nil {
		if repo_model.IsErrUserDoesNotHaveAccessToRepo(err) {
			ctx.Error(http.StatusBadRequest, "UserDoesNotHaveAccessToRepo", err.Error())
		} else {
			log.Error(err.Error())
			ctx.JSON(http.StatusInternalServerError, private.Response{
				Err: err.Error(),
			})
		}

		return
	}

	ctx.JSON(http.StatusOK, private.HookProcReceiveResult{
		Results: results,
	})
}
