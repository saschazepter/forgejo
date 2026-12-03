// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package eventsource

import (
	"context"
	"time"

	activities_model "forgejo.org/models/activities"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/modules/graceful"
	"forgejo.org/modules/json"
	"forgejo.org/modules/log"
	"forgejo.org/modules/process"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/timeutil"
	"forgejo.org/modules/util/donotpanic"
	"forgejo.org/services/convert"
)

// Init starts this eventsource
func (m *Manager) Init() {
	if setting.UI.Notification.EventSourceUpdateTime <= 0 {
		return
	}
	// m.Run protects against panics internally on each loop of the eventsource detection.  Outside of that protection,
	// the only code is at server-startup and it is reasonable for a panics to cause server shutdown there.
	//
	// nosemgrep: unsafe-goroutine
	go graceful.GetManager().RunWithShutdownContext(m.Run)
}

// Run runs the manager within a provided context
func (m *Manager) Run(ctx context.Context) {
	ctx, _, finished := process.GetManager().AddTypedContext(ctx, "Service: EventSource", process.SystemProcessType, true)
	defer finished()

	then := timeutil.TimeStampNow().Add(-2)
	timer := time.NewTicker(setting.UI.Notification.EventSourceUpdateTime)
loop:
	for {
		select {
		case <-ctx.Done():
			timer.Stop()
			break loop
		case <-timer.C:
			// Protect against panics; there's no `recover()` in this method so any unexpected panic in this code would
			// cause a server crash, but it's more resilient to log an error and continue to attempt to operate.
			donotpanic.SafeFunc(func() {
				m.mutex.Lock()
				connectionCount := len(m.messengers)
				m.mutex.Unlock()
				if connectionCount == 0 {
					// No listeners so the source can be paused until a new connection occurs
					log.Trace("Pausing the eventsource")
					select {
					case <-ctx.Done():
						break
					case <-m.connection:
						log.Trace("Connection detected - restarting the eventsource")
						// OK we're back so lets reset the timer and start again
						// We won't change the "then" time because there could be concurrency issues
						select {
						case <-timer.C:
							break
						default:
							break
						}
					}
					return
				}

				now := timeutil.TimeStampNow().Add(-2)

				uidCounts, err := activities_model.GetUIDsAndNotificationCounts(ctx, then, now)
				if err != nil {
					log.Error("Unable to get UIDcounts: %v", err)
				}
				for _, uidCount := range uidCounts {
					m.SendMessage(uidCount.UserID, &Event{
						Name: "notification-count",
						Data: uidCount,
					})
				}
				then = now

				if setting.Service.EnableTimetracking {
					usersStopwatches, err := issues_model.GetUIDsAndStopwatch(ctx)
					if err != nil {
						log.Error("Unable to get GetUIDsAndStopwatch: %v", err)
						return
					}

					for uid, stopwatches := range usersStopwatches {
						apiSWs, err := convert.ToStopWatches(ctx, stopwatches)
						if err != nil {
							if !issues_model.IsErrIssueNotExist(err) {
								log.Error("Unable to APIFormat stopwatches: %v", err)
							}
							continue
						}
						dataBs, err := json.Marshal(apiSWs)
						if err != nil {
							log.Error("Unable to marshal stopwatches: %v", err)
							continue
						}
						m.SendMessage(uid, &Event{
							Name: "stopwatches",
							Data: string(dataBs),
						})
					}
				}
			})
		}
	}
	m.UnregisterAll()
}
