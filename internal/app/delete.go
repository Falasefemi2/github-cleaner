package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

// InvalidName is a requested name that cannot be used for deletion.
type InvalidName struct {
	Name   string
	Reason string
}

// DeletePlan is the resolved outcome of matching requested names against the
// account's repositories. Matching is exact (case-insensitive) and never
// partial.
type DeletePlan struct {
	Owner      string
	Targets    []github.Repository
	NotFound   []string
	Invalid    []InvalidName
	Duplicates []string
}

// Empty reports whether there is nothing safe to delete.
func (p DeletePlan) Empty() bool {
	return len(p.Targets) == 0
}

// PlanDeletion resolves names to repositories. GitHub repository names are
// case-insensitive, so matching is case-insensitive but still exact.
func PlanDeletion(owner string, requested []string, repos []github.Repository) DeletePlan {
	plan := DeletePlan{Owner: owner}
	byName := make(map[string]github.Repository, len(repos))
	for _, repo := range repos {
		byName[strings.ToLower(repo.Name)] = repo
	}

	seen := make(map[string]bool, len(requested))
	for _, raw := range requested {
		name := strings.TrimSpace(raw)
		if name == "" {
			plan.Invalid = append(
				plan.Invalid,
				InvalidName{Name: raw, Reason: "empty repository name"},
			)
			continue
		}
		if strings.ContainsAny(name, `/\`) {
			plan.Invalid = append(plan.Invalid, InvalidName{
				Name:   name,
				Reason: "expected a bare repository name; owner/name and paths are not accepted",
			})
			continue
		}
		if strings.ContainsAny(name, " \t") {
			plan.Invalid = append(plan.Invalid, InvalidName{
				Name:   name,
				Reason: "repository names cannot contain spaces",
			})
			continue
		}

		key := strings.ToLower(name)
		if seen[key] {
			plan.Duplicates = append(plan.Duplicates, name)
			continue
		}
		seen[key] = true

		repo, ok := byName[key]
		if !ok {
			plan.NotFound = append(plan.NotFound, name)
			continue
		}
		if !strings.EqualFold(repo.Owner.Login, owner) {
			plan.Invalid = append(plan.Invalid, InvalidName{
				Name:   name,
				Reason: fmt.Sprintf("repository belongs to %q, not %q", repo.Owner.Login, owner),
			})
			continue
		}
		plan.Targets = append(plan.Targets, repo)
	}
	return plan
}

// DeleteFailure records one repository that could not be deleted.
type DeleteFailure struct {
	Name string
	Err  error
}

// DeleteReport is the result of a delete run.
type DeleteReport struct {
	Plan      DeletePlan
	DryRun    bool
	Confirmed bool
	Aborted   bool
	Deleted   []string
	Failed    []DeleteFailure
}

// ConfirmFunc asks the user to approve a deletion plan.
type ConfirmFunc func(ctx context.Context, plan DeletePlan) (bool, error)

// DeleteRunner performs dry-run and real deletions. It never deletes without
// an explicit confirmation callback.
type DeleteRunner struct {
	Client      RepositoryAPI
	Owner       string
	Out         io.Writer
	DryRun      bool
	Confirm     ConfirmFunc
	Concurrency int
}

// Run resolves names, prints exactly what would be deleted, and either stops
// (dry run / refusal) or deletes each target after a fresh ownership check.
func (r *DeleteRunner) Run(ctx context.Context, names []string) (DeleteReport, error) {
	var report DeleteReport
	report.DryRun = r.DryRun

	repos, err := r.Client.ListRepositories(ctx, r.Owner)
	if err != nil {
		return report, fmt.Errorf("fetch repositories for %s: %w", r.Owner, err)
	}

	plan := PlanDeletion(r.Owner, names, repos)
	report.Plan = plan
	r.printPlan(plan)

	if plan.Empty() {
		fmt.Fprintln(r.out(), "No matching repositories. Nothing to delete.")
		return report, nil
	}

	if r.DryRun {
		fmt.Fprintln(r.out(), "DRY RUN: No repository has been deleted.")
		fmt.Fprintln(
			r.out(),
			"This is a permanent action. Re-run with --execute to delete the repositories above.",
		)
		return report, nil
	}

	if r.Confirm == nil {
		return report, errors.New("refusing to delete: no confirmation handler configured")
	}
	fmt.Fprintln(r.out(), "This is a permanent action and cannot be undone.")
	confirmed, err := r.Confirm(ctx, plan)
	if err != nil {
		return report, fmt.Errorf("confirmation failed: %w", err)
	}
	if !confirmed {
		report.Aborted = true
		fmt.Fprintln(r.out(), "Aborted. No repositories were deleted.")
		return report, nil
	}
	report.Confirmed = true

	results := r.deleteTargets(ctx, plan.Targets)
	for _, result := range results {
		if result.Err != nil {
			report.Failed = append(report.Failed, DeleteFailure{Name: result.Name, Err: result.Err})
			fmt.Fprintf(r.out(), "FAILED   %s: %v\n", result.Name, result.Err)
			continue
		}
		report.Deleted = append(report.Deleted, result.Name)
		fmt.Fprintf(r.out(), "DELETED  %s\n", result.Name)
	}

	r.printSummary(report)
	return report, nil
}

type deleteResult struct {
	Name string
	Err  error
}

// deleteTargets runs independent repository deletions concurrently while
// limiting the number of in-flight API operations. Results stay in target
// order so output and reports remain deterministic.
func (r *DeleteRunner) deleteTargets(
	ctx context.Context,
	targets []github.Repository,
) []deleteResult {
	results := make([]deleteResult, len(targets))
	workers := r.Concurrency
	if workers <= 0 {
		workers = 1
	}
	if workers > len(targets) {
		workers = len(targets)
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for index := range jobs {
				name := targets[index].Name
				if err := ctx.Err(); err != nil {
					results[index] = deleteResult{Name: name, Err: err}
					continue
				}
				results[index] = deleteResult{Name: name, Err: r.deleteOne(ctx, targets[index])}
			}
		}()
	}
	for index := range targets {
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	return results
}

// deleteOne re-fetches the repository immediately before deleting it. This
// catches renames/transfers and prevents deleting a repository that is no
// longer owned by the configured account.
func (r *DeleteRunner) deleteOne(ctx context.Context, target github.Repository) error {
	fresh, err := r.Client.GetRepository(ctx, r.Owner, target.Name)
	if err != nil {
		return fmt.Errorf("pre-delete ownership check failed: %w", err)
	}
	if !strings.EqualFold(fresh.Owner.Login, r.Owner) {
		return fmt.Errorf("refusing to delete: repository is now owned by %q", fresh.Owner.Login)
	}
	if !strings.EqualFold(fresh.Name, target.Name) {
		return fmt.Errorf(
			"refusing to delete: repository name changed from %q to %q",
			target.Name,
			fresh.Name,
		)
	}
	if err := r.Client.DeleteRepository(ctx, r.Owner, fresh.Name); err != nil {
		return err
	}
	return nil
}

func (r *DeleteRunner) printPlan(plan DeletePlan) {
	out := r.out()
	if len(plan.Targets) > 0 {
		fmt.Fprintf(out, "Repositories selected for deletion (%d):\n", len(plan.Targets))
		for _, repo := range plan.Targets {
			fmt.Fprintf(out, "  Name:       %s\n", repo.Name)
			fmt.Fprintf(out, "  URL:        %s\n", repo.HTMLURL)
			fmt.Fprintf(out, "  Visibility: %s\n", repo.VisibilityLabel())
			fmt.Fprintf(out, "  Owner:      %s\n", repo.Owner.Login)
			fmt.Fprintf(out, "  Archived:   %t\n", repo.Archived)
			fmt.Fprintln(out)
		}
	}
	if len(plan.NotFound) > 0 {
		fmt.Fprintf(out, "Not found in %s's repositories (%d):\n", plan.Owner, len(plan.NotFound))
		for _, name := range plan.NotFound {
			fmt.Fprintf(out, "  - %s\n", name)
		}
		fmt.Fprintln(out)
	}
	if len(plan.Invalid) > 0 {
		fmt.Fprintf(out, "Rejected (%d):\n", len(plan.Invalid))
		for _, invalid := range plan.Invalid {
			fmt.Fprintf(out, "  - %s: %s\n", invalid.Name, invalid.Reason)
		}
		fmt.Fprintln(out)
	}
	if len(plan.Duplicates) > 0 {
		fmt.Fprintf(
			out,
			"Duplicates ignored (%d): %s\n\n",
			len(plan.Duplicates),
			strings.Join(plan.Duplicates, ", "),
		)
	}
}

func (r *DeleteRunner) printSummary(report DeleteReport) {
	out := r.out()
	fmt.Fprintf(
		out,
		"\nDeleted %d of %d selected repositories.\n",
		len(report.Deleted),
		len(report.Plan.Targets),
	)
	if len(report.Failed) > 0 {
		fmt.Fprintf(out, "%d deletion(s) FAILED:\n", len(report.Failed))
		for _, failure := range report.Failed {
			fmt.Fprintf(out, "  - %s: %v\n", failure.Name, failure.Err)
		}
	}
}

func (r *DeleteRunner) out() io.Writer {
	if r.Out == nil {
		return io.Discard
	}
	return r.Out
}
