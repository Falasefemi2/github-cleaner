# github-cleaner

A small, safety-first Go CLI for auditing and deleting repositories owned by a
single GitHub account. It fetches every repository
across every API page, supports search/filter/export, and makes destructive
operations deliberately hard to trigger by accident.

> **Repository deletion is permanent.** This tool defaults to dry-run mode and
> never deletes anything without an explicit execution flag *and* confirmation.

---

## Features

- Fetch **all** repositories using GitHub REST pagination (Link headers with a
  page-number fallback).
- List, search, filter, sort, and inspect repositories.
- Export to CSV or JSON.
- Cleanup insights: stale, archived, forked, empty, and similarly named repos.
- Individual and bulk deletion by exact repository name.
- Import names from a text file.
- Interactive Bubble Tea terminal UI with search, multi-select, details, and
  confirmation.
- Credentials from `GITHUB_TOKEN`, `GH_TOKEN`, or the GitHub CLI.
- Token-safe errors: credentials are never printed or logged.
- Tests use `httptest` and fakes. **The test suite never contacts GitHub.**

---

## Requirements

- Go **1.26+** (the project uses Bubble Tea v2).
- A GitHub account and a token with repository read + delete permissions.
- Windows, macOS, or Linux. The primary deliverable is
  `github-cleaner.exe` for Windows.

The checked-in module uses:

- [Cobra](https://github.com/spf13/cobra) for commands and flags.
- [Bubble Tea v2](https://charm.land/bubbletea/v2) for the interactive UI
  (`charm.land/bubbletea/v2`; the successor to
  `github.com/charmbracelet/bubbletea`).
- The Go standard library for HTTP, JSON, CSV, and everything else.

---

## Build

From the project directory:

```powershell
go build -trimpath -ldflags "-s -w -X github.com/Falasefemi2/github-cleaner/internal/version.Version=1.0.0" -o github-cleaner.exe .
```

Or use the helper script:

```powershell
.\build.ps1              # builds version 1.0.0
.\build.ps1 -Version 1.1.0
```

Run the test suite first:

```powershell
go test ./...
go vet ./...
```

Run without building:

```powershell
go run . list
```

The repository already includes a built `github-cleaner.exe` after running the
build command. Windows Terminal is recommended for the interactive UI.

---

## Authentication

Credentials are resolved in this order:

1. `GITHUB_TOKEN`
2. `GH_TOKEN`
3. `gh auth token` (if the GitHub CLI is installed and logged in)

If both `GITHUB_TOKEN` and `GH_TOKEN` are set, they must contain the same
credential. If they differ, the tool stops instead of silently selecting a
possibly stale token; unset the old variable and retry.

The token is read into memory, sent only to the GitHub API in the
`Authorization` header, and never included in output or errors.

### Option A: GitHub CLI

```powershell
gh auth login
gh auth refresh -s delete_repo
github-cleaner auth
```

`gh auth refresh -s delete_repo` is important: the default GitHub CLI scopes
include `repo`, but **not** `delete_repo`. Without it, listing works and
deletion returns `403`.

### Option B: Personal access token (recommended here)

Create a token at <https://github.com/settings/tokens>.

| Token type | Required permissions |
|---|---|
| Classic PAT | `repo` (private repo access) and **`delete_repo`** |
| Fine-grained PAT | Repository access: **All repositories** (or all repos you may delete); Repository permissions: **Metadata: Read**, **Administration: Read and write** |

For a classic PAT, `delete_repo` is required; for a fine-grained PAT,
`Administration: Read and write` is required. A token with `public_repo` only
can read public repositories but cannot delete anything.

Set the token for the current PowerShell session:

```powershell
$env:GITHUB_TOKEN = "github_pat_xxxxxxxxxxxxxxxxxxxx"
```

Or persist it for your user account (open a new terminal afterwards):

```powershell
[Environment]::SetEnvironmentVariable("GITHUB_TOKEN", "github_pat_xxxxxxxxxxxxxxxxxxxx", "User")
```

Bash/Zsh:

```bash
export GITHUB_TOKEN="github_pat_xxxxxxxxxxxxxxxxxxxx"
```

Do **not** commit tokens to source control, paste them into issues, or pass them
as command-line arguments (arguments are visible to other processes).

### Verify

```powershell
github-cleaner auth
```

Example output:

```text
Credential source: GITHUB_TOKEN
Authenticated as:  Falasefemi2
Configured owner:  Falasefemi2
Status:            OK
```

### Configuration variables

| Variable | Default | Purpose |
|---|---|---|
| `GITHUB_TOKEN` | — | Personal access token (highest priority) |
| `GH_TOKEN` | — | Alternative token variable |
| `GITHUB_OWNER` | `Falasefemi2` | Account whose repositories are managed |
| `GITHUB_API_URL` | `https://api.github.com` | Advanced: GitHub Enterprise or a local test server |
| `NO_COLOR` | — | Set to any value to disable ANSI colors in the interactive UI |

The tool refuses to run if the token belongs to a different account than
`GITHUB_OWNER`. This prevents accidentally operating on someone else's
repositories.

---

## Commands

Every data command (`auth`, `list`, `search`, `insights`, `export`, `delete`,
`interactive`) fetches fresh data from GitHub; there is no local cache. Use the
built-in help at any time:

```powershell
github-cleaner help
github-cleaner help delete
github-cleaner delete --help
```

> **Windows PowerShell:** if you run the binary from the project folder without
> adding it to `PATH`, prefix it with `.\`:
> `.\github-cleaner.exe list`. The examples below use `github-cleaner` for
> brevity. To use the short form from anywhere, add
> `C:\Users\FEMI\github-cleaner` to your user `PATH` and open a new terminal.

### Quick reference

| Command | What it does | Can delete? |
|---|---|---|
| `auth` | Show credential source and verify the account | No |
| `list` | List repositories with filters and sorting | No |
| `search <term>` | Search names and descriptions | No |
| `insights` | Suggest stale, archived, forked, empty, and similar repositories | No |
| `export` | Export all repositories to CSV or JSON | No |
| `delete [names...]` | Delete exact repository names | Yes: `--execute` plus confirmation |
| `interactive` | Terminal UI with search and multi-select | Yes: `--execute` plus `y` |
| `completion <shell>` | Generate shell completion | No |
| `help [command]` | Show help | No |

### Global flags

| Flag | Applies to | Meaning |
|---|---|---|
| `-h`, `--help` | every command | Show help and exit |
| `-v`, `--version` | root command | Print the version and exit |

```powershell
github-cleaner --version
github-cleaner --help
github-cleaner help delete
```

### auth

```powershell
github-cleaner auth
```

No command-specific flags (only `-h`/`--help`). Prints the credential source, the
authenticated GitHub login, the configured owner, and a status line:

```text
Credential source: GITHUB_TOKEN
Authenticated as:  Falasefemi2
Configured owner:  Falasefemi2
Status:            OK
```

A login/owner mismatch prints `MISMATCH`; commands that fetch or delete
repositories then refuse to run. Run this command first after setting or
changing a token.

### list

```powershell
github-cleaner list [flags]
```

Lists every repository owned by `GITHUB_OWNER`, across all API pages, with the
columns `NAME`, `VISIBILITY`, `ARCHIVED`, `FORK`, `LAST ACTIVITY`, and
`DESCRIPTION`.

| Flag | Accepted values | Default | Notes |
|---|---|---|---|
| `--visibility` | `all`, `public`, `private`, `internal` | `all` | `internal` is for GitHub Enterprise |
| `--archived` | `any`, `yes`, `no` | `any` | Bare `--archived` means `yes` |
| `--fork` | `any`, `yes`, `no` | `any` | Bare `--fork` means `yes` |
| `--sort` | `name`, `updated`, `created` | `name` | `updated` and `created` are newest first |
| `-h`, `--help` | — | — | Show help |

Examples:

```powershell
github-cleaner list
github-cleaner list --visibility private
github-cleaner list --visibility public --sort updated
github-cleaner list --archived
github-cleaner list --archived=no
github-cleaner list --fork
github-cleaner list --fork=no
github-cleaner list --archived --fork=no --sort created
```

### search

```powershell
github-cleaner search <term> [flags]
```

Searches repository names and descriptions, case-insensitively. Matching here is
intentionally **partial**; deletion always uses **exact** names.

- `<term>` is required. Multiple words are joined with spaces, so
  `search book api` searches for `book api`.
- `--name-only` ignores descriptions.
- `--visibility`, `--archived`, `--fork`, and `--sort` work exactly as in
  `list`.

| Flag | Purpose |
|---|---|
| `--name-only` | Match repository names only |
| `--visibility` | `all`, `public`, `private`, `internal` |
| `--archived` | `any`, `yes`, `no` |
| `--fork` | `any`, `yes`, `no` |
| `--sort` | `name`, `updated`, `created` |
| `-h`, `--help` | Show help |

Examples:

```powershell
github-cleaner search frontend
github-cleaner search ecommerce --visibility public
github-cleaner search api --name-only --fork=no
github-cleaner search book api --sort updated
```

### insights

```powershell
github-cleaner insights [flags]
```

Non-destructive cleanup suggestions. This command never deletes anything.

| Flag | Accepted values | Default | Notes |
|---|---|---|---|
| `--stale-days` | integer greater than `0` | `365` | Age before a repository is considered stale |
| `-h`, `--help` | — | — | Show help |

Sections:

- Not updated in N+ days (uses the later of `updated_at` and `pushed_at`).
- Archived repositories.
- Forked repositories.
- Empty repositories (GitHub `size == 0`; a heuristic).
- Similar names (normalized name collisions and shared name prefixes).

Examples:

```powershell
github-cleaner insights
github-cleaner insights --stale-days 730
github-cleaner insights --stale-days 90
```

### export

```powershell
github-cleaner export [flags]
```

Exports **every** repository owned by the configured account. The filters and
sort options from `list`/`search` do not apply to `export`.

| Flag | Accepted values | Default | Notes |
|---|---|---|---|
| `--format` | `csv`, `json` | `csv` | Output format |
| `-o`, `--output` | file path or `-` | `repositories.<format>` | `-` writes to stdout |
| `-h`, `--help` | — | — | Show help |

Examples:

```powershell
github-cleaner export
github-cleaner export --format json
github-cleaner export --format csv --output repos.csv
github-cleaner export --format json --output repos.json
github-cleaner export --format json --output -
```

CSV and JSON include the repository name, full name, description, visibility,
URL, archived/fork/empty flags, language, size in KB, default branch, stars, and
the created/updated/pushed/last-activity timestamps.

### delete

```powershell
github-cleaner delete [repository...] [flags]
```

Deletes repositories owned by the configured account. **Dry run is the
default.** Nothing reaches GitHub's delete API unless `--execute` is supplied.

| Flag | Meaning |
|---|---|
| `--file <path>` | Read names from a file, one per line; can be combined with positional names |
| `--execute` | Actually delete the repositories |
| `--dry-run` | Force preview mode; cannot be combined with `--execute` |
| `--yes` | Skip the typed confirmation; requires `--execute` |
| `--concurrency <n>` | Delete up to `n` repositories at once (default: `4`) |
| `-h`, `--help` | Show help |

Rules:

- Names are matched **exactly** and case-insensitively (`OLD-PROJECT` matches
  `old-project`). Partial names never match.
- `owner/name` paths, paths with `/` or `\`, empty names, and names containing
  spaces are rejected.
- Duplicates are reported and ignored.
- Every requested name is checked; missing names are listed.
- Every target must belong to `GITHUB_OWNER`.
- Immediately before each delete, the repository is re-fetched and its
  owner/name are verified again. Renamed or transferred repositories are
  refused.
- Live deletions use bounded concurrency. Each repository still completes its
  fresh ownership check immediately before its delete, and results are printed
  in the original selection order. Lower `--concurrency` if GitHub reports
  secondary rate limits; use `--concurrency 1` for strictly sequential mode.
- Results are reported per repository. A deletion failure makes the command
  exit non-zero and is never silently skipped.
- Not-found or rejected names are reported but do not by themselves fail the
  run; no repository is deleted for them.

Examples:

```powershell
# Preview only: the default
github-cleaner delete old-project
github-cleaner delete old-project --dry-run

# Delete one repository (asks for typed confirmation)
github-cleaner delete old-project --execute

# Bulk delete by exact name
github-cleaner delete repo-one repo-two repo-three --execute

# Read names from a file
github-cleaner delete --file repos-to-delete.txt --execute

# Faster bulk deletion with eight in-flight repositories
github-cleaner delete --file repos-to-delete.txt --execute --yes --concurrency 8

# Combine positional names with a file
github-cleaner delete extra-repo --file repos-to-delete.txt --execute

# Automation: skip the typed prompt (still requires --execute)
github-cleaner delete old-project --execute --yes
```

Dry-run output:

```text
Repositories selected for deletion (1):
  Name:       old-project
  URL:        https://github.com/Falasefemi2/old-project
  Visibility: public
  Owner:      Falasefemi2
  Archived:   false

DRY RUN: No repository has been deleted.
This is a permanent action. Re-run with --execute to delete the repositories above.
```

With `--execute`:

```text
This is a permanent action and cannot be undone.

Type "delete" to confirm deletion of 1 repository(ies): delete
DELETED  old-project

Deleted 1 of 1 selected repositories.
```

Anything other than the exact word `delete` (case-insensitive) aborts the run;
an empty line or end of input counts as a cancellation. A dry run never prompts
and never calls the delete API.

File format (`--file`):

```text
# Lines starting with # are ignored.
# Blank lines are ignored.
old-project
repo-two
repo-three
```

#### Deleting in batches

Deletion is by exact name, not by page number. To delete a page-sized batch,
put that batch in its own file and preview it first:

```powershell
# page1.txt: one exact repository name per line
github-cleaner delete --file page1.txt
github-cleaner delete --file page1.txt --execute
```

Repeat with `page2.txt`, `page3.txt`, and so on. To build the files, export
everything first and filter the CSV:

```powershell
github-cleaner export --format csv --output repos.csv
```

You can also use the interactive UI to filter and multi-select a batch; see
[interactive](#interactive).

> **Delete permissions:** a classic PAT needs the `delete_repo` scope. A
> fine-grained PAT needs **Administration: Read and write** repository
> permission. Without it, listing and dry runs work but every live deletion
> fails with a `403` permission error.

### interactive

```powershell
github-cleaner interactive [flags]
```

Opens a full-screen terminal UI for browsing, searching, selecting, and deleting
repositories.

| Flag | Meaning |
|---|---|
| `--execute` | Enable live deletion after confirmation; default is dry run |
| `--dry-run` | Force dry-run mode; cannot be combined with `--execute` |
| `-h`, `--help` | Show help |

The UI requires a real terminal on both stdin and stdout. If input is piped or
output is redirected, the command exits immediately with an error; use `list`,
`search`, `export`, or `delete` in scripts and CI.

Keys:

| Key | Action |
|---|---|
| `↑`/`↓`, `j`/`k` | Move |
| `PgUp`/`PgDn` | Move a page |
| `g`/`G`, `Home`/`End` | Jump to start/end |
| `/` | Search names and descriptions (live) |
| `Enter` | Repository details |
| `Space` | Select/deselect current repository |
| `a` | Select all visible (filtered) repositories |
| `c` | Clear selection |
| `d` | Review selected repositories and confirm deletion |
| `y` | Confirm deletion on the confirmation screen |
| `n`/`Esc` | Cancel |
| `?` | Help |
| `q` | Quit |

Typical batch workflow:

```powershell
# 1. Preview in dry-run mode
github-cleaner interactive

# 2. Filter with /, select with Space (or a for all visible), press d, then y.
# 3. Quit with q, then repeat in live mode:
github-cleaner interactive --execute
```

Interactive live deletion also supports `--concurrency <n>` and defaults to
four concurrent repositories.

The header always shows `DRY RUN` or `LIVE`. The confirmation screen lists the
selected repositories, warns if some selected repositories are hidden by the
current search filter, and requires `y`. In live mode, each deletion is preceded
by a fresh ownership check. Deleted repositories disappear from the list, so you
can continue with the next batch.

Selection is not saved after you quit. `a` selects everything matching the
current filter, not just the visible screen. Set `NO_COLOR=1` to disable ANSI
colors.

### completion

```powershell
github-cleaner completion <shell>
```

Generates a completion script for `bash`, `zsh`, `fish`, or `powershell`. Each
subcommand supports `--no-descriptions`.

```powershell
# PowerShell: load for the current session
github-cleaner completion powershell | Out-String | Invoke-Expression

# PowerShell: persist for new sessions
github-cleaner completion powershell | Out-File -Append -Encoding utf8 $PROFILE
```

```bash
# Bash
source <(github-cleaner completion bash)
```

```zsh
# Zsh
source <(github-cleaner completion zsh)
```

```fish
# Fish
github-cleaner completion fish | source
```

The generated scripts call `github-cleaner`, so the binary must be on `PATH` for
completion to work.

### help

```powershell
github-cleaner help
github-cleaner help delete
github-cleaner delete --help
```

Cobra's built-in help is available on every command.

### Exit status

| Code | Meaning |
|---|---|
| `0` | Success, including a dry run, a cancelled confirmation, and "nothing matched" |
| `1` | An error occurred: missing/invalid token, network or API error, or one or more deletion failures |

A bulk delete that partially fails prints each failure and exits `1`.

### Environment variables

| Variable | Default | Purpose |
|---|---|---|
| `GITHUB_TOKEN` | — | Personal access token (highest priority) |
| `GH_TOKEN` | — | Alternative token variable |
| `GITHUB_OWNER` | `Falasefemi2` | Account whose repositories are managed |
| `GITHUB_API_URL` | `https://api.github.com` | Advanced: GitHub Enterprise or a local test server |
| `NO_COLOR` | — | Set to any value to disable ANSI colors in the interactive UI |

See [Configuration variables](#configuration-variables) for details.

### Typical safe workflow

```powershell
# 1. Verify the account
github-cleaner auth

# 2. Audit before deleting
github-cleaner list --sort updated
github-cleaner insights --stale-days 365
github-cleaner export --format csv --output backup.csv

# 3. Preview a deletion
github-cleaner delete old-project

# 4. Execute only after the preview looks right
github-cleaner delete old-project --execute
```

---

## How pagination works

The client calls:

```text
GET /user/repos?affiliation=owner&per_page=100&sort=full_name&direction=asc
```

It follows the `Link` header's `rel="next"` page until no next page exists. If
GitHub omits the header, it keeps requesting the next page while full pages
(100 items) keep arriving, stopping on a short page. A safety cap of 1,000 pages
prevents runaway loops. Results are filtered to repositories whose owner matches
the configured account.

Private repositories require a token with the appropriate scope; a token without
it will simply not see them.

---

## Safety model

1. **Dry run is the default.** `--execute` is required to reach the delete API.
2. **Explicit confirmation.** `--execute` still requires typing `delete` unless
   `--yes` is also supplied. The interactive UI requires `y` on a review screen.
3. **Account verification.** The token's login must match `GITHUB_OWNER` before
   any repository data is fetched.
4. **Exact matching only.** No prefix, substring, or fuzzy deletion matching.
5. **Per-repository preflight.** Immediately before each delete, the repository
   is re-fetched and its owner/name are verified. A transferred or renamed
   repository is refused.
6. **Redirects are not followed.** A `301`/`302` on a DELETE is treated as an
   error, not a success, preventing deletion of a repository at a redirect
   target.
7. **Failures are visible.** Each failure is printed and makes the CLI exit
   non-zero. Nothing is silently skipped.
8. **No automatic retries.** Rate limits are reported with reset/retry
   information instead of being retried behind your back.

There is no undo command. Treat every `--execute` run as permanent.

---

## Rate limits

GitHub's REST API limits requests per hour. When a limit is hit, the CLI prints
the reset time (or `Retry-After`) and exits. Fetching 257 repositories normally
requires only three paginated requests plus one `/user` verification request.

Deletion adds one `GET` preflight plus one `DELETE` per repository. If you are
close to the limit, wait for the reset or use a token with a higher limit.

---

## Project layout

```text
github-cleaner/
├── main.go
├── go.mod
├── go.sum
├── build.ps1
├── README.md
├── repos-to-delete.example.txt
├── cmd/
│   ├── root.go          # command tree, auth, runtime wiring
│   ├── list.go          # list + search
│   ├── insights.go
│   ├── export.go
│   ├── delete.go        # flags + typed confirmation
│   ├── interactive.go
│   └── output.go
├── internal/
│   ├── github/          # REST client, pagination, errors
│   ├── config/          # env/gh token resolution
│   ├── app/             # account verification, deletion planning/runner
│   ├── cleanup/         # filters, sorting, insights, file import
│   ├── export/          # CSV/JSON writers
│   └── tui/             # Bubble Tea model and views
└── ...
```

Design notes:

- Consumer-side interfaces (`app.RepositoryAPI`, `tui.API`) make command and UI
  logic testable with fakes.
- All HTTP calls accept a `context.Context`.
- Errors are wrapped with `%w` so `errors.Is` works for auth, permission,
  not-found, and rate-limit cases.
- The GitHub client takes an injectable base URL and HTTP client for `httptest`.

---

## Tests

```powershell
go test ./...
go test ./... -v
go test ./internal/github -run Pagination -v
```

Coverage includes:

- Authentication and token precedence.
- Pagination via `Link` headers and the no-header fallback.
- Repository fetching and JSON decoding.
- Rate limits (`403` primary, `429` secondary), permission errors, and 401s.
- Redirect refusal for DELETE.
- Exact (never partial) name matching and duplicate handling.
- Search/filter/sort logic.
- Dry-run behavior and confirmation safeguards.
- Individual, bulk, and file-based deletion.
- Per-repository ownership re-checks and failure reporting.
- CSV/JSON export.
- Bubble Tea search, selection, details, dry-run, live deletion, and failures.
- End-to-end CLI tests against a local `httptest` GitHub API, including
  pagination, dry-run, confirmed deletion, abort, rate limits, account mismatch,
  export, insights, and `auth`.

No test uses real credentials or contacts `api.github.com`.

---

## Troubleshooting

| Symptom | Fix |
|---|---|
| `no GitHub token found` | Set `GITHUB_TOKEN`/`GH_TOKEN` or run `gh auth login` |
| `401` / `token was rejected` | Token is invalid, expired, or revoked |
| `403` on delete | Classic PAT needs `delete_repo`; fine-grained needs Administration: Read and write |
| `404` on a repository you can see | Token may lack private-repo access, or the name/owner is wrong |
| `422` on delete | GitHub rejected the request; inspect the API message for validation details |
| both token variables conflict | Unset the stale variable; the tool never chooses between different credentials |
| `rate limit exceeded` | Wait until the printed reset time |
| `refusing to operate on another account` | Token belongs to a different login; set `GITHUB_OWNER` only if intentional |
| `gh auth token failed` | Run `gh auth login`, or use `GITHUB_TOKEN` |
| Interactive UI looks odd | Use Windows Terminal; ANSI color is disabled when `NO_COLOR` is set |
| No repositories listed | Check token scopes and `GITHUB_OWNER` |

---

## Limitations

- Only repositories **owned by the configured user account** are managed.
  Organization repositories are excluded even if the token can access them.
- "Empty" is based on GitHub's reported size in KB and is a heuristic.
- "Stale" is based on update/push timestamps and is a suggestion, not a rule.
- No database, cache, or background service; every command fetches fresh data.
- Rate limits apply; there is no automatic waiting or retry.
- Deletion is permanent. Use dry runs and exports before executing.
