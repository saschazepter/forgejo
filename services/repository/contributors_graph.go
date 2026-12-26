// Copyright 2023 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repository

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"forgejo.org/models/avatars"
	repo_model "forgejo.org/models/repo"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/container"
	"forgejo.org/modules/git"
	"forgejo.org/modules/gitrepo"
	"forgejo.org/modules/graceful"
	"forgejo.org/modules/json"
	"forgejo.org/modules/log"
	"forgejo.org/modules/process"
	"forgejo.org/modules/setting"
	api "forgejo.org/modules/structs"
	"forgejo.org/modules/sync"

	"code.forgejo.org/go-chi/cache"
)

const contributorStatsCacheKey = "GetContributorStats/%s/%s"

var (
	ErrAwaitGeneration  = errors.New("generation is taken place, retry later")
	contributorDataPool = sync.MutexMap{}
)

type WeekData struct {
	Week      int64 `json:"week"`      // Starting day of the week as Unix timestamp
	Additions int   `json:"additions"` // Number of additions in that week
	Deletions int   `json:"deletions"` // Number of deletions in that week
	Commits   int   `json:"commits"`   // Number of commits in that week
}

// ContributorData represents statistical git commit count data
type ContributorData struct {
	Name         string              `json:"name"`  // Display name of the contributor
	Login        string              `json:"login"` // Login name of the contributor in case it exists
	AvatarLink   string              `json:"avatar_link"`
	HomeLink     string              `json:"home_link"`
	TotalCommits int64               `json:"total_commits"`
	Weeks        map[int64]*WeekData `json:"weeks"`
}

// ExtendedCommitStats contains information for commit stats with author data
type ExtendedCommitStats struct {
	Author    *api.CommitUser  `json:"author"`
	CoAuthors []*git.Signature `json:"co_authors"`
	Stats     *api.CommitStats `json:"stats"`
}

const layout = time.DateOnly

func findLastSundayBeforeDate(dateStr string) (string, error) {
	date, err := time.Parse(layout, dateStr)
	if err != nil {
		return "", err
	}

	weekday := date.Weekday()
	daysToSubtract := int(weekday) - int(time.Sunday)
	if daysToSubtract < 0 {
		daysToSubtract += 7
	}

	lastSunday := date.AddDate(0, 0, -daysToSubtract)
	return lastSunday.Format(layout), nil
}

// GetContributorStats returns contributors stats for git commits for given revision or default branch
func GetContributorStats(ctx context.Context, cache cache.Cache, repo *repo_model.Repository, revision string) (map[string]*ContributorData, error) {
	// as GetContributorStats is resource intensive we cache the result
	cacheKey := fmt.Sprintf(contributorStatsCacheKey, repo.FullName(), revision)

	// If there's no data in the cache for this repository and revision, then
	// check if you can lock the key in the contributor data pool. If not, then
	// there's already a goroutine working on generating the data. If you can lock
	// it then start the goroutine and give it the release function as 'finish'
	// function. In all cases return to the client that generation started or is
	// still being done and they should check in later to get the result.
	if !cache.IsExist(cacheKey) {
		locked, release := contributorDataPool.TryLock(cacheKey)
		if !locked {
			release()
			return nil, ErrAwaitGeneration
		}

		go func() {
			defer func() {
				if r := recover(); r != nil {
					log.Error("PANIC during generateContributorStats: %v\nStacktrace: %s", r, log.Stack(2))
				}
			}()
			generateContributorStats(release, cache, cacheKey, repo, revision)
		}()

		return nil, ErrAwaitGeneration
	}

	switch v := cache.Get(cacheKey).(type) {
	case error:
		return nil, v
	case string:
		var cachedStats map[string]*ContributorData
		return cachedStats, json.Unmarshal([]byte(v), &cachedStats)
	default:
		return nil, errors.New("unexpected type in cache detected")
	}
}

// getExtendedCommitStats return the list of *ExtendedCommitStats for the given revision
func getExtendedCommitStats(repo *git.Repository, revision string /*, limit int */) ([]*ExtendedCommitStats, error) {
	baseCommit, err := repo.GetCommit(revision)
	if err != nil {
		return nil, err
	}
	stdoutReader, stdoutWriter, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = stdoutReader.Close()
		_ = stdoutWriter.Close()
	}()

	gitCmd := git.NewCommand(repo.Ctx, "log", "--shortstat", "--no-merges", "--pretty=format:---%n%aN%n%aE%n%as%n%(trailers:key=Co-authored-by,unfold,separator=%x00)", "--reverse")
	// AddOptionFormat("--max-count=%d", limit)
	gitCmd.AddDynamicArguments(baseCommit.ID.String())

	var extendedCommitStats []*ExtendedCommitStats
	stderr := new(strings.Builder)
	err = gitCmd.Run(&git.RunOpts{
		Dir:    repo.Path,
		Stdout: stdoutWriter,
		Stderr: stderr,
		PipelineFunc: func(ctx context.Context, cancel context.CancelFunc) error {
			_ = stdoutWriter.Close()
			scanner := bufio.NewScanner(stdoutReader)
			// The trailers of a commit are one line, it can be longer than the default limit of 64 KiB
			scanner.Buffer(nil, 16*1024*1024)

			// atMarker is true when the "---" line of the next commit is read already
			atMarker := false
			for atMarker || scanner.Scan() {
				if !atMarker && strings.TrimSpace(scanner.Text()) != "---" {
					continue
				}
				scanner.Scan()
				authorName := strings.TrimSpace(scanner.Text())
				scanner.Scan()
				authorEmail := strings.TrimSpace(scanner.Text())
				scanner.Scan()
				date := strings.TrimSpace(scanner.Text())
				scanner.Scan()
				coAuthors := scanner.Text()
				scanner.Scan()
				stats := strings.TrimSpace(scanner.Text())
				// An empty commit has no line with stats: the next commit follows, or the end of the output
				atMarker = stats == "---"
				if authorName == "" || authorEmail == "" || date == "" {
					// FIXME: find a better way to parse the output so that we will handle this properly
					log.Warn("Something is wrong with git log output, skipping...")
					log.Warn("authorName: %s,  authorEmail: %s,  date: %s,  stats: %s", authorName, authorEmail, date, stats)
					continue
				}
				//  1 file changed, 1 insertion(+), 1 deletion(-)
				fields := strings.Split(stats, ",")

				commitStats := api.CommitStats{}
				for _, field := range fields[1:] {
					parts := strings.Split(strings.TrimSpace(field), " ")
					value, contributionType := parts[0], parts[1]
					amount, _ := strconv.Atoi(value)

					if strings.HasPrefix(contributionType, "insertion") {
						commitStats.Additions = amount
					} else {
						commitStats.Deletions = amount
					}
				}
				commitStats.Total = commitStats.Additions + commitStats.Deletions
				scanner.Text() // empty line at the end

				res := &ExtendedCommitStats{
					Author: &api.CommitUser{
						Identity: api.Identity{
							Name:  authorName,
							Email: authorEmail,
						},
						Date: date,
					},
					CoAuthors: git.ParseCoAuthors(strings.ReplaceAll(coAuthors, "\x00", "\n")),
					Stats:     &commitStats,
				}
				extendedCommitStats = append(extendedCommitStats, res)
			}
			_ = stdoutReader.Close()
			return scanner.Err()
		},
	})
	if err != nil {
		return nil, fmt.Errorf("Failed to get ContributorsCommitStats for repository.\nError: %w\nStderr: %s", err, stderr)
	}

	return extendedCommitStats, nil
}

func generateContributorStats(done func(), cache cache.Cache, cacheKey string, repo *repo_model.Repository, revision string) {
	desc := fmt.Sprintf("Generated contributor stats [%s]", cacheKey)
	ctx, _, finished := process.GetManager().AddTypedContext(graceful.GetManager().HammerContext(), desc, process.NormalProcessType, true)
	defer done()
	defer finished()

	gitRepo, err := gitrepo.OpenRepository(ctx, repo)
	if err != nil {
		log.Error("OpenRepository[repo=%q]: %v", repo.FullName(), err)
		return
	}
	defer gitRepo.Close()

	extendedCommitStats, err := getExtendedCommitStats(gitRepo, revision)
	if err != nil {
		log.Error("getExtendedCommitStats[repo=%q revision=%q]: %v", repo.FullName(), revision, err)
		return
	}
	if len(extendedCommitStats) == 0 {
		log.Error("No commit stats were returned [repo=%q revision=%q]", repo.FullName(), revision)
		return
	}

	layout := time.DateOnly

	unknownUserAvatarLink := user_model.NewGhostUser().AvatarLinkWithSize(ctx, 0)
	contributorsCommitStats := make(map[string]*ContributorData)
	contributorsCommitStats["total"] = &ContributorData{
		Name:  "Total",
		Weeks: make(map[int64]*WeekData),
	}
	total := contributorsCommitStats["total"]

	users := make(map[string]*user_model.User)

	for _, v := range extendedCommitStats {
		startingOfWeek, _ := findLastSundayBeforeDate(v.Author.Date)

		val, _ := time.Parse(layout, startingOfWeek)
		week := val.UnixMilli()

		if total.Weeks[week] == nil {
			total.Weeks[week] = &WeekData{
				Additions: 0,
				Deletions: 0,
				Commits:   0,
				Week:      week,
			}
		}

		// The author and the co-authors are each credited once per commit
		credited := make(container.Set[string])
		authors := append([]*git.Signature{{Name: v.Author.Name, Email: v.Author.Email}}, v.CoAuthors...)
		for _, author := range authors {
			userEmail := author.Email
			// "total" is the key of the overall statistics
			if len(userEmail) == 0 || userEmail == "total" {
				continue
			}
			u, ok := users[userEmail]
			if !ok {
				u, err = user_model.GetUserByEmail(ctx, userEmail)
				if err != nil && !user_model.IsErrUserNotExist(err) {
					log.Error("GetUserByEmail[repo=%q revision=%q]: %v", repo.FullName(), revision, err)
				}
				users[userEmail] = u
			}
			if u != nil {
				// update userEmail with user's primary email address so
				// that different mail addresses will linked to same account
				userEmail = u.GetEmail()
			}
			if !credited.Add(strings.ToLower(userEmail)) {
				continue
			}
			// duplicated logic
			if _, ok := contributorsCommitStats[userEmail]; !ok {
				if u == nil {
					avatarLink := avatars.GenerateEmailAvatarFastLink(ctx, userEmail, 0)
					if avatarLink == "" {
						avatarLink = unknownUserAvatarLink
					}
					contributorsCommitStats[userEmail] = &ContributorData{
						Name:       author.Name,
						AvatarLink: avatarLink,
						Weeks:      make(map[int64]*WeekData),
					}
				} else {
					contributorsCommitStats[userEmail] = &ContributorData{
						Name:       u.DisplayName(),
						Login:      u.LowerName,
						AvatarLink: u.AvatarLinkWithSize(ctx, 0),
						HomeLink:   u.HomeLink(),
						Weeks:      make(map[int64]*WeekData),
					}
				}
			}
			// Update user statistics
			user := contributorsCommitStats[userEmail]

			if user.Weeks[week] == nil {
				user.Weeks[week] = &WeekData{
					Additions: 0,
					Deletions: 0,
					Commits:   0,
					Week:      week,
				}
			}
			user.Weeks[week].Additions += v.Stats.Additions
			user.Weeks[week].Deletions += v.Stats.Deletions
			user.Weeks[week].Commits++
			user.TotalCommits++
		}

		// Update overall statistics
		total.Weeks[week].Additions += v.Stats.Additions
		total.Weeks[week].Deletions += v.Stats.Deletions
		total.Weeks[week].Commits++
		total.TotalCommits++
	}

	data, err := json.Marshal(contributorsCommitStats)
	if err != nil {
		log.Error("json.Marshal[repo=%q revision=%q]: %v", repo.FullName(), revision, err)
		return
	}

	// Store the data as an string, to make it uniform what data type is returned
	// from caches.
	if err := cache.Put(cacheKey, string(data), setting.CacheService.TTLSeconds()); err != nil {
		log.Error("cache.Put[repo=%q revision=%q]: %v", repo.FullName(), revision, err)
		return
	}
}
