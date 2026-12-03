package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Falasefemi2/github-cleaner/internal/github"
)

type fakeClient struct {
	login      string
	userErr    error
	repos      []github.Repository
	listErr    error
	getFunc    func(owner, name string) (github.Repository, error)
	deleteFunc func(owner, name string) error

	listCalls   int
	getCalls    []string
	deleteCalls []string
}

func (f *fakeClient) AuthenticatedUser(context.Context) (string, error) {
	return f.login, f.userErr
}

func (f *fakeClient) ListRepositories(context.Context, string) ([]github.Repository, error) {
	f.listCalls++
	if f.listErr != nil {
		return nil, f.listErr
	}
	return append([]github.Repository(nil), f.repos...), nil
}

func (f *fakeClient) GetRepository(
	_ context.Context,
	owner, name string,
) (github.Repository, error) {
	f.getCalls = append(f.getCalls, owner+"/"+name)
	if f.getFunc != nil {
		return f.getFunc(owner, name)
	}
	for _, repo := range f.repos {
		if strings.EqualFold(repo.Name, name) {
			return repo, nil
		}
	}
	return github.Repository{}, fmt.Errorf("%w: %s", github.ErrNotFound, name)
}

func (f *fakeClient) DeleteRepository(_ context.Context, owner, name string) error {
	f.deleteCalls = append(f.deleteCalls, owner+"/"+name)
	if f.deleteFunc != nil {
		return f.deleteFunc(owner, name)
	}
	return nil
}

func testRepo(name string) github.Repository {
	return github.Repository{
		Name:       name,
		FullName:   "Falasefemi2/" + name,
		Owner:      github.Owner{Login: "Falasefemi2"},
		HTMLURL:    "https://github.com/Falasefemi2/" + name,
		Visibility: "public",
	}
}

func TestVerifyAccount(t *testing.T) {
	tests := []struct {
		name    string
		client  *fakeClient
		wantErr string
	}{
		{name: "match", client: &fakeClient{login: "Falasefemi2"}},
		{name: "case insensitive", client: &fakeClient{login: "falasefemi2"}},
		{
			name:    "mismatch",
			client:  &fakeClient{login: "someone-else"},
			wantErr: "refusing to operate on another account",
		},
		{
			name:    "api error",
			client:  &fakeClient{login: "Falasefemi2", userErr: errors.New("boom")},
			wantErr: "verify GitHub account",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewService(tt.client, "Falasefemi2")
			err := svc.VerifyAccount(context.Background())
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("VerifyAccount: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestServiceRepositoriesSortsByName(t *testing.T) {
	client := &fakeClient{repos: []github.Repository{testRepo("zulu"), testRepo("alpha")}}
	svc := NewService(client, "Falasefemi2")

	repos, err := svc.Repositories(context.Background())
	if err != nil {
		t.Fatalf("Repositories: %v", err)
	}
	if repos[0].Name != "alpha" || repos[1].Name != "zulu" {
		t.Fatalf("not sorted: %+v", repos)
	}
}

func TestServiceRepositoriesError(t *testing.T) {
	client := &fakeClient{listErr: errors.New("network down")}
	svc := NewService(client, "Falasefemi2")
	_, err := svc.Repositories(context.Background())
	if err == nil || !strings.Contains(err.Error(), "network down") {
		t.Fatalf("error = %v", err)
	}
}

func TestPlanDeletion(t *testing.T) {
	repos := []github.Repository{
		testRepo("old-project"),
		testRepo("repo"),
		testRepo("other"),
		{
			Name:  "org-repo",
			Owner: github.Owner{Login: "some-org"},
		},
	}

	tests := []struct {
		name        string
		requested   []string
		wantTargets string
		wantMissing string
		wantInvalid int
		wantDup     int
	}{
		{name: "exact", requested: []string{"old-project"}, wantTargets: "old-project"},
		{
			name:        "case insensitive exact",
			requested:   []string{"OLD-PROJECT"},
			wantTargets: "old-project",
		},
		{name: "never partial", requested: []string{"old"}, wantMissing: "old"},
		{
			name:        "multiple preserves order",
			requested:   []string{"repo", "old-project"},
			wantTargets: "repo,old-project",
		},
		{name: "duplicates", requested: []string{"repo", "REPO"}, wantTargets: "repo", wantDup: 1},
		{name: "not found", requested: []string{"nope"}, wantMissing: "nope"},
		{name: "slash rejected", requested: []string{"Falasefemi2/repo"}, wantInvalid: 1},
		{name: "empty rejected", requested: []string{"   "}, wantInvalid: 1},
		{name: "foreign owner rejected", requested: []string{"org-repo"}, wantInvalid: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := PlanDeletion("Falasefemi2", tt.requested, repos)
			if got := joinNames(plan.Targets); got != tt.wantTargets {
				t.Errorf("targets = %q, want %q", got, tt.wantTargets)
			}
			if got := strings.Join(plan.NotFound, ","); got != tt.wantMissing {
				t.Errorf("not found = %q, want %q", got, tt.wantMissing)
			}
			if len(plan.Invalid) != tt.wantInvalid {
				t.Errorf(
					"invalid = %d, want %d (%+v)",
					len(plan.Invalid),
					tt.wantInvalid,
					plan.Invalid,
				)
			}
			if len(plan.Duplicates) != tt.wantDup {
				t.Errorf("duplicates = %d, want %d", len(plan.Duplicates), tt.wantDup)
			}
		})
	}
}

func TestDeleteRunnerDryRunNeverDeletes(t *testing.T) {
	client := &fakeClient{repos: []github.Repository{testRepo("old-project")}}
	var out bytes.Buffer
	confirmCalled := false

	runner := &DeleteRunner{
		Client: client,
		Owner:  "Falasefemi2",
		Out:    &out,
		DryRun: true,
		Confirm: func(context.Context, DeletePlan) (bool, error) {
			confirmCalled = true
			return true, nil
		},
	}

	report, err := runner.Run(context.Background(), []string{"old-project"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if confirmCalled {
		t.Fatal("confirmation must not be requested during a dry run")
	}
	if len(client.deleteCalls) != 0 || len(client.getCalls) != 0 {
		t.Fatalf(
			"dry run made destructive calls: delete=%v get=%v",
			client.deleteCalls,
			client.getCalls,
		)
	}
	if !report.DryRun || len(report.Deleted) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}

	output := out.String()
	for _, want := range []string{"old-project", "https://github.com/Falasefemi2/old-project", "Visibility: public", "DRY RUN: No repository has been deleted."} {
		if !strings.Contains(output, want) {
			t.Errorf("output missing %q:\n%s", want, output)
		}
	}
}

func TestDeleteRunnerAborted(t *testing.T) {
	client := &fakeClient{repos: []github.Repository{testRepo("old-project")}}
	var out bytes.Buffer

	runner := &DeleteRunner{
		Client: client,
		Owner:  "Falasefemi2",
		Out:    &out,
		Confirm: func(context.Context, DeletePlan) (bool, error) {
			return false, nil
		},
	}

	report, err := runner.Run(context.Background(), []string{"old-project"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !report.Aborted {
		t.Fatal("expected aborted report")
	}
	if len(client.deleteCalls) != 0 {
		t.Fatalf("aborted run deleted repositories: %v", client.deleteCalls)
	}
	if !strings.Contains(out.String(), "Aborted. No repositories were deleted.") {
		t.Fatalf("output = %s", out.String())
	}
}

func TestDeleteRunnerExecutesAfterConfirmation(t *testing.T) {
	client := &fakeClient{repos: []github.Repository{testRepo("one"), testRepo("two")}}
	var out bytes.Buffer
	var confirmedPlan DeletePlan

	runner := &DeleteRunner{
		Client: client,
		Owner:  "Falasefemi2",
		Out:    &out,
		Confirm: func(_ context.Context, plan DeletePlan) (bool, error) {
			confirmedPlan = plan
			return true, nil
		},
	}

	report, err := runner.Run(context.Background(), []string{"one", "two"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !report.Confirmed {
		t.Fatal("expected confirmed report")
	}
	if len(confirmedPlan.Targets) != 2 {
		t.Fatalf("confirmation saw %d targets", len(confirmedPlan.Targets))
	}
	if got := strings.Join(client.deleteCalls, ","); got != "Falasefemi2/one,Falasefemi2/two" {
		t.Fatalf("delete calls = %s", got)
	}
	if len(report.Deleted) != 2 || len(report.Failed) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if !strings.Contains(out.String(), "Deleted 2 of 2") {
		t.Fatalf("output = %s", out.String())
	}
}

func TestDeleteRunnerReportsFailures(t *testing.T) {
	client := &fakeClient{
		repos: []github.Repository{testRepo("good"), testRepo("bad")},
		deleteFunc: func(_ string, name string) error {
			if name == "bad" {
				return errors.New("permission denied")
			}
			return nil
		},
	}
	var out bytes.Buffer

	runner := &DeleteRunner{
		Client: client,
		Owner:  "Falasefemi2",
		Out:    &out,
		Confirm: func(context.Context, DeletePlan) (bool, error) {
			return true, nil
		},
	}

	report, err := runner.Run(context.Background(), []string{"good", "bad"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(report.Deleted) != 1 || report.Deleted[0] != "good" {
		t.Fatalf("deleted = %v", report.Deleted)
	}
	if len(report.Failed) != 1 || report.Failed[0].Name != "bad" {
		t.Fatalf("failed = %+v", report.Failed)
	}
	if !strings.Contains(out.String(), "FAILED   bad: permission denied") {
		t.Fatalf("output = %s", out.String())
	}
}

func TestDeleteRunnerRefusesChangedOwnership(t *testing.T) {
	client := &fakeClient{
		repos: []github.Repository{testRepo("transferred")},
		getFunc: func(owner, name string) (github.Repository, error) {
			repo := testRepo(name)
			repo.Owner.Login = "someone-else"
			return repo, nil
		},
	}
	var out bytes.Buffer

	runner := &DeleteRunner{
		Client: client,
		Owner:  "Falasefemi2",
		Out:    &out,
		Confirm: func(context.Context, DeletePlan) (bool, error) {
			return true, nil
		},
	}

	report, err := runner.Run(context.Background(), []string{"transferred"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(client.deleteCalls) != 0 {
		t.Fatalf("deleted a repository owned by another account: %v", client.deleteCalls)
	}
	if len(report.Failed) != 1 || !strings.Contains(report.Failed[0].Err.Error(), "now owned by") {
		t.Fatalf("failed = %+v", report.Failed)
	}
}

func TestDeleteRunnerRefusesRenamedRepository(t *testing.T) {
	client := &fakeClient{
		repos: []github.Repository{testRepo("old-name")},
		getFunc: func(owner, name string) (github.Repository, error) {
			return testRepo("new-name"), nil
		},
	}

	runner := &DeleteRunner{
		Client: client,
		Owner:  "Falasefemi2",
		Out:    &bytes.Buffer{},
		Confirm: func(context.Context, DeletePlan) (bool, error) {
			return true, nil
		},
	}

	report, err := runner.Run(context.Background(), []string{"old-name"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(client.deleteCalls) != 0 {
		t.Fatalf("deleted after rename: %v", client.deleteCalls)
	}
	if len(report.Failed) != 1 || !strings.Contains(report.Failed[0].Err.Error(), "name changed") {
		t.Fatalf("failed = %+v", report.Failed)
	}
}

func TestDeleteRunnerPreflightFailureIsReported(t *testing.T) {
	client := &fakeClient{
		repos: []github.Repository{testRepo("gone")},
		getFunc: func(owner, name string) (github.Repository, error) {
			return github.Repository{}, fmt.Errorf("%w: gone", github.ErrNotFound)
		},
	}

	runner := &DeleteRunner{
		Client: client,
		Owner:  "Falasefemi2",
		Out:    &bytes.Buffer{},
		Confirm: func(context.Context, DeletePlan) (bool, error) {
			return true, nil
		},
	}

	report, err := runner.Run(context.Background(), []string{"gone"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(client.deleteCalls) != 0 {
		t.Fatalf("delete called after failed preflight: %v", client.deleteCalls)
	}
	if len(report.Failed) != 1 ||
		!strings.Contains(report.Failed[0].Err.Error(), "ownership check failed") {
		t.Fatalf("failed = %+v", report.Failed)
	}
}

func TestDeleteRunnerRequiresConfirmationHandler(t *testing.T) {
	client := &fakeClient{repos: []github.Repository{testRepo("repo")}}
	runner := &DeleteRunner{Client: client, Owner: "Falasefemi2", Out: &bytes.Buffer{}}

	_, err := runner.Run(context.Background(), []string{"repo"})
	if err == nil || !strings.Contains(err.Error(), "confirmation") {
		t.Fatalf("error = %v", err)
	}
	if len(client.deleteCalls) != 0 {
		t.Fatal("deleted without confirmation")
	}
}

func TestDeleteRunnerNothingFound(t *testing.T) {
	client := &fakeClient{repos: []github.Repository{testRepo("repo")}}
	var out bytes.Buffer
	runner := &DeleteRunner{
		Client: client,
		Owner:  "Falasefemi2",
		Out:    &out,
		Confirm: func(context.Context, DeletePlan) (bool, error) {
			t.Fatal("confirmation must not be requested when nothing matches")
			return false, nil
		},
	}

	report, err := runner.Run(context.Background(), []string{"missing"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(report.Deleted) != 0 || len(client.deleteCalls) != 0 {
		t.Fatal("unexpected deletion")
	}
	if !strings.Contains(out.String(), "No matching repositories") {
		t.Fatalf("output = %s", out.String())
	}
}

func TestDeleteRunnerListError(t *testing.T) {
	client := &fakeClient{listErr: errors.New("rate limited")}
	runner := &DeleteRunner{
		Client: client,
		Owner:  "Falasefemi2",
		Out:    &bytes.Buffer{},
		DryRun: true,
	}
	_, err := runner.Run(context.Background(), []string{"repo"})
	if err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("error = %v", err)
	}
}

func joinNames(repos []github.Repository) string {
	out := make([]string, len(repos))
	for i, repo := range repos {
		out[i] = repo.Name
	}
	return strings.Join(out, ",")
}
