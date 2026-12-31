# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.12.1] - 2026-12-30

### Fixed

- The help examples showed real email addresses. All examples now use addresses at example.com, and a test keeps it so.
- The README says which fields of a Linear app an agent needs.
- The `/linear` skill explains `--workspace`.

## [1.12.0] - 2026-12-30

### Changed

- **Breaking for agents:** `--assignee` now accepts only people. An agent that used `--assignee me` must use `--delegate me`; the error says so. Nothing changes for `--assignee me` when you are logged in as a person.
- Assigning an agent no longer removes the owner of the issue. Delegating an issue without an owner makes you the owner, or the owner configured for the agent.
- Issue text shows both the assignee and the delegate. It showed only one before.
- Go library: `Client.AssignIssue` and `Client.UpdateIssue` return an error if the assignee is an agent, instead of setting the delegate. Set `DelegateID`.

### Added

- `issues assign` and `issues delegate` set the person who owns an issue and the agent who works on it.
- `--delegate` on `issues list`, `issues create`, `issues update` and `search`. `none` works for `--assignee` and `--delegate`.
- Named agents: `auth login --agent <name>` stores any number of agent logins without a browser. Select one with `--agent`, `LINEAR_AGENT`, or `agent:` in `.linear.yaml`. `auth list` shows them.
- A notice when a newer version is available, at most once a day. `LINEAR_NO_UPDATE_CHECK=1` turns it off.
- `--completed-after` and `--completed-before` on `issues list` and `search`. JSON shows `completedAt`; the detailed form also shows `startedAt` and `canceledAt`. Compact JSON now has the label names. (#53)
- `--project none`, `--cycle none`, `--parent none` and `--due none` clear a field on `issues update`. On `issues create`, `--project none` ignores the folder's default project. (#64)
- `projects list --status` finds projects by status name or type. Project output shows the status name, such as "Paused"; JSON has it in `status`, and `state` is still the type. (#62, thanks @FelixLisczyk)
- `--content` on `projects create` and `projects update` writes the project's document, which has no length limit. (#69, thanks @torarnv)
- Project milestones: `milestones list|get|create|update|delete`, and `--milestone` on `issues list`, `issues create`, `issues update` and `search`. (#57, thanks @martin-piliar)
- Several Linear workspaces: `linear auth login --workspace work`, then `--workspace work`, `LINEAR_WORKSPACE=work` or `workspace: work` in `.linear.yaml`. `auth list` shows them. (#2, #43, thanks @jzillmann)
- The settings folder follows `XDG_CONFIG_HOME`. An earlier login in `~/.config/linear` still works. (#43)
- Project links: `projects link`, `projects links`, `projects unlink`. (#65, asked by @torarnv)
- Project comments and status updates: `projects comment`, `projects comment --update --health at-risk`, `projects comments`, `projects updates`. (#66, asked by @torarnv)
- `issues update --labels none` removes all labels, and label lists show the group of a label. (#63, thanks @FelixLisczyk)
- `issues comments --output json`, with the parent of each reply. (#76, thanks @FelixLisczyk)
- `users list --limit`. The list stopped at 50 without a word.

### Fixed

- `projects update --state started` could set a project to "Paused", because Linear has several statuses of the type "started". `--state` now takes a status name. A type still works if only one status has it; else the error lists the names.
- `issues update` moved an issue to the default project of the folder, even without `--project`.
- JSON shows an empty list as `[]`, not as `null`, for labels, children, attachments and comments. `null` means that the command did not load them. (#74, thanks @FelixLisczyk)
- A team could not be found by its ID, and teams after the first 50 not at all. (#71, #72, thanks @TheRealAlexV)
- `issues get --output json` cut comments at 200 characters and removed their Markdown, and stopped at 50 comments. (#76, thanks @FelixLisczyk)
- Errors show Linear's explanation, such as "description must be shorter than or equal to 255 characters", instead of a piece of our request. (#63, #69)
- `projects create` sends all fields at once, so a failure cannot leave a half-filled project.
- Agents could not find issues delegated to them: `issues list` checked only the assignee.
- `--assignee none` searched for a user named "none". (#46)
- Users are found by full name as well as by handle, ignoring upper and lower case. An exact match wins over partial ones.
- `issues list` and `search` never returned the delegate of an issue.
- `linear init` no longer removes other settings from `.linear.yaml`.
- Login files are replaced in one step, so parallel sessions never read a half-written file.
- `issues update` moved an issue to the default team in `.linear.yaml`. Only an explicit `--team` moves it now.
- `issues update --remove-labels` could not remove the last label.
- `cycles analyze --assignee` counted the whole team's points in cycles where the person had no issues.
- `search` with a dependency filter ignored `--output json`, `--exclude-labels`, `--created-*` and `--format`.
- `search --priority 0` ignored the filter. `--priority` also accepts names such as `high`.
- `cycles analyze` had the conservative and the optimistic plan the wrong way round. The conservative plan is now the smaller one. This also changes `GenerateCapacityRecommendation` in the Go library.
- `cycles analyze --output json` printed text. Empty label and state lists did too.
- A change that lost its connection was sent again, which could create an issue or comment twice. It now fails and tells you to check Linear first, for every kind of lost connection. (#77, reported by @VisarDomi)
- `search --has-blockers`, `--has-dependencies`, `--has-circular-deps`, `--max-depth`, `--blocked-by` and `--blocks` looked only at the first page of issues. They now check the whole team. Only open issues count.
- `search <text> --type cycles|projects|users|all` ignored the text. `--type all --output json` is now one JSON object.
- `deps` drew all issues at the same level instead of as a tree, and `deps --team` read only the first page.
- Lists named a next-page command that did not exist. `--after` now works on `issues list`, `search`, `cycles list`, `users list` and `documents list`.
- `issues list --sort` ignored unknown values. They are now an error.
- `issues comments` cut each comment at 200 characters. It shows the full text, oldest first. The documented `--last` flag now exists.
- `issues comment` and `issues reply` said they read stdin without a flag, but they did not. Use `--body -`.
- Shortened titles could cut an umlaut or emoji in half.
- `issues blocked-by`, `issues blocking` and `issues dependencies` did not read Linear's links and answered "none" for blocked issues. (#68, reported by @torarnv)
- If `issues create` cannot add a `--blocked-by` or `--depends-on` link, the error names the created issue, so it is not created a second time.
- `tasks export` left out blockers without a word when it could not read them.
- The skills and the README showed flags that do not exist. A test now checks every example.
- `cycles analyze --assignee` read only the first 100 issues of a cycle, so the points of a person were too low in larger cycles. `--count` above 100 is now an error; it silently became 10.
- `cycles analyze --assignee` counted issues without an estimate as 0 points, but the team analysis counts them as 1. Both count 1 now.
- `--cycle next` is documented but did not exist.
- `projects list`, team lists and label lists stopped without a word. Projects now have `--after`; teams and labels are read completely.
- With `--output json`, a list that has more results says so on stderr. The JSON does not change. (#54)
- Two sessions that renew the same expired login at once no longer break each other.
- Users are found by email in upper or lower case. `--labels` also accepts label IDs.
- `projects list --mine` no longer shows an issue count. It counted at most 50 issues, of all people.
- `issues react` always failed. It works now for issues and comments.
- `issues comments` stopped at 50 comments. It reads all of them.
- `--cycle current` is documented but did not exist. A cycle such as "2026 planning" was read as cycle number 2026, and an exact cycle name lost to longer names.
- Projects and cycles are found by name in the whole team, not only among the first 100.
- `issues list --output json` left out the estimate and the due date. (#73, reported by @FelixLisczyk)
- Go library: `BatchUpdateIssues` and sorting in `ListAllIssues` always failed. `ListAllIssues` ignored date and excluded-label filters when they stood alone. `GetUser` found only the first 250 users. An empty ID in `UpdateIssueInput` clears the field.

## [1.11.0] - 2026-09-13

### Added

- `documents` command (alias `docs`) — full CRUD for Linear documents: `list`, `get`, `create`, `update`, `delete`. Documents live under exactly one parent: `--project`, `--issue`, or `--team` (`create` falls back to the `.linear.yaml` default project, then team). `get`/`update`/`delete` accept a UUID, a slug, or the full Linear document URL. Content comes from `--content "text"`, `--content -` (stdin), or `--content-file <path>`. `list` filters by parent and `--query` (title match), supports `--include-archived`, and never returns bodies; `get` does. `update` with a parent flag moves the document and clears the old parent. All subcommands support `--output json` and `--format minimal|compact|detailed|full`. `delete` moves the document to trash (Linear does not hard-delete documents).

## [1.10.0] - 2026-07-14

### Added

- `issues create --output json` — return the full created issue as JSON so scripted callers can read `.identifier` / `.url` unambiguously instead of scraping text (#59).

### Fixed

- `issues create` no longer echoes the description back. It rendered the new issue at `full` verbosity, which re-printed the entire description the caller had just supplied and buried the identifier on line 1 under it. Reading the tail of that output, a *successful* create was indistinguishable from a failed one — so callers retried a write that had already landed and filed duplicate issues. It now prints the identifier on the first line and the URL, and nothing else. The first output line is `ABC-123: <title>` before and after, so scripts parsing the leading identifier keep working (#59).

## [1.9.1] - 2026-07-13

### Fixed

- `linear --help`, `--version`, and `completion` no longer require authentication. The client was initialized eagerly for every non-`auth` command, so on a machine with no stored token and no `LINEAR_API_KEY` (e.g. a CI smoke test running before secrets are in scope), `linear --help` exited 1 with "not authenticated" instead of printing usage. Bare `linear`, `-h`/`--help`/`--version` in any position, and the `help`/`version`/`completion` subcommands now skip client initialization; real commands still fail fast with the auth error (#58).

## [1.9.0] - 2026-05-21

### Added

- `issues export <issue-id> <folder>` — export a complete ticket into an LLM-ready folder: writes `<Identifier>.md` with the full description and all comments, downloads every inline image and uploaded-file attachment into `assets/`, and rewrites references to local relative paths. External attachment cards (GitHub, Figma, Slack) are listed under a References section.
- `issues slug <issue-id>` — print a filesystem-friendly worktree/branch slug (e.g. `cen-123_fix_login_bug`): lowercase, underscore-separated, capped at 60 characters, trimming whole trailing words. Prints only the slug for use in scripts like `git worktree add "../$(linear issues slug CEN-123)"`.
- `DownloadBytes` method on the attachment client returning raw content plus a suggested filename (no cache prefix) for programmatic use.
- `issues list` date filters: `--created-since` (relative durations like `24h`, `7d`, `2w`), `--created-after` and `--created-before` (ISO-8601 timestamps) (#52, #50).
- Restructured `triage` skill with an analysis-framework reference, plus skill-review CI workflows (#45).

### Fixed

- Include the `creator` field in issue GraphQL projections so it is populated on returned issues (#51, #49).

## [1.8.1] - 2026-05-06

### Fixed

- `attachments download` now preserves original filenames using Content-Disposition header (previously saved xlsx, json, etc. as `.bin`)
- Expanded MIME type → extension mapping to 20+ types (json, xlsx, docx, csv, txt, zip, mp4, etc.)

### Added

- `--dir` flag for `attachments download` to specify output directory
- `--filename` flag for `attachments download` to override output filename
- `DownloadToFile` method on attachment client for programmatic use with directory/filename control

## [1.8.0] - 2026-04-28

### Added

- Expose `Parent` field on `core.Label` for label-group consumers (#48)

## [1.7.0] - 2026-04-27

### Added

- `--add-labels` and `--remove-labels` flags for `issues update` — additive/subtractive label management (#44)
- Moved `internal/linear` to `pkg/linear` so the GraphQL client can be imported as a library (#47)

### Fixed

- OAuth token refresh bugs: AuthMode loss and scope corruption on refresh (#42)

## [1.6.1] - 2026-02-25

### Fixed

- `linear teams labels <team> --output json` now correctly outputs JSON instead of silently falling back to text
- `linear teams states <team> --output json` had the same bug — also fixed

## [1.6.0] - 2026-02-24

### Added

**Private Attachment Downloads (#40):**
- Added `attachments download` command for private `uploads.linear.app` URLs
- Auth header support for authenticated download of private uploads
- Added `attachments get` alias for usability
- Help hints for downloading private image URLs from issue descriptions

**Standardized API Key Auth (#41):**
- Standardized env-based auth on `LINEAR_API_KEY` as the single canonical env var
- Removed runtime fallback to deprecated `LINEAR_API_TOKEN`
- Correct auth header behavior: `lin_api_*` keys sent without `Bearer`, OAuth tokens with `Bearer`
- Updated CLI auth/init/onboard/status messaging to reference `LINEAR_API_KEY`

### Fixed

**Atomic Issue Creation (#38):**
- Issue creation is now a single atomic `issueCreate` mutation instead of create-then-update
- Prevents orphaned issues when optional fields (labels, state, assignee, etc.) fail validation
- Automated callers that retry on failure no longer produce duplicates

## [1.5.0] - 2026-02-16

### Added

**Attachment Commands (GitHub #36):**
- Added `linear attachments list <issue-id>` to list attachment objects on an issue
- Added `linear attachments create <issue-id>` with `--url` for external links and `--file` for file uploads
- Added `linear attachments update <id>` to update attachment title/subtitle
- Added `linear attachments delete <id>` to remove attachments
- File uploads (`--file`) upload to Linear CDN then create real attachment objects (sidebar cards, not inline markdown)
- `--file` defaults `--title` to the filename when not specified
- URL is used as an idempotent key — same URL on same issue updates rather than duplicates
- Supports `--output json` for automation
- Help text clarifies distinction between `attachments create` (sidebar cards) and `--attach` (inline image embeds)

**New `--format detailed` Verbosity Level:**
- Added `detailed` format between `compact` and `full`: `minimal → compact → detailed → full`
- `detailed` shows truncated comments + a hint to use `linear issues comments <id>` for full text
- `full` now shows truly untruncated comment bodies (adopting PR #24's semantic)
- `issues get` default changed from `full` to `detailed` to preserve existing behavior

**Comment Display:**
- `linear issues comments <id>` now shows full comment bodies instead of truncating to 200 characters
- Added `--last N` flag to `issues comments` to show only the N most recent comments

**Default Project Configuration:**
- `.linear.yaml` now supports an optional `project` field for setting a default project
- New `GetDefaultProject()` follows the same pattern as `GetDefaultTeam()`
- Commands with `--project` flag (`issues list`, `issues create`, `issues update`, `search`, `deps`) fall back to the configured default when no explicit `--project` flag is provided
- Users can manually add `project: my-project` to their `.linear.yaml`

**`--project` Flag Extended to Search and Deps (PR #13):**
- `--project` / `-P` flag now works on `search` and `deps` commands (v1.4.9 only added it to `issues list`)
- Server-side GraphQL filtering for `search`; client-side filtering for `deps`
- Team-scoped resolution: when `--team` is provided, only that team's projects are searched

**Labels CRUD Commands (PR #20):**
- New `linear labels list` - List labels for a team
- New `linear labels create` - Create a new label
- New `linear labels update` - Update an existing label
- New `linear labels delete` - Delete a label
- Labels are team-scoped; uses native Linear GraphQL mutations
- Agent-mode gate: clear error when OAuth app lacks label management permissions

**`--exclude-labels` and `--sort` Flags (PR #22):**
- Added `--exclude-labels` / `-L` to `issues list` and `search` to filter out issues with specific labels
- Added `--sort` / `-s` flag to `issues list` (`created`, `updated`)
- Server-side filtering via GraphQL `every.id.nin`

**Comma-Separated `--state` Values (PR #18):**
- `--state` now accepts comma-separated workflow states on `issues list` and `search`
- Example: `--state "Backlog,Todo,In Progress"`
- Matches existing `--labels` comma-separated behavior

### Fixed

**Native Issue Relations (PR #9, GitHub #6):**
- `--blocked-by` and `--depends-on` flags now use native Linear relations (`issueRelationCreate`) instead of metadata storage
- Fixed "no fields to update" error when using `--blocked-by` or `--depends-on` without other flags on `issues update`
- Fixed silent no-op when `--blocked-by` or `--depends-on` were combined with other flags (e.g. `--labels`)
- Relations created with these flags are now visible in Linear's UI immediately

**OAuth Token Refresh (PR #8, GitHub #7):**
- Fixed OAuth token expiring daily and requiring re-authentication
- Root cause: `initializeClient()` used a static token provider (`NewClientWithAuthMode`) instead of the existing refresh-capable provider (`NewClientWithTokenPath`)
- Secondary fix: `NewClientWithTokenPath` now preserves `authMode` on the client struct, maintaining user/agent distinction
- Tokens are now refreshed automatically (proactive before expiry, reactive on 401)
- Legacy tokens (no refresh token) and `LINEAR_API_TOKEN` env var continue to work unchanged

**GetIssue Missing Fields (GitHub #31):**
- `issues get` now returns priority, estimate, dueDate, labels, cycle, and delegate across all query paths
- Fixed `GetIssueWithParentContext` missing the `project` field — issues with parents showed `project: null`
- Fixed `GetIssueWithProjectContext` and `GetIssueWithParentContext` missing comments and attachments — data was fetched by `GetIssue` then silently replaced by context variants that lacked these fields

**GetIssue Attachment Shadowing (GitHub #34):**
- Fixed `GetIssue` response struct shadowing `core.Issue.Attachments` via struct embedding
- Attachments from Linear UI or integrations (Slack, GitHub PRs, Figma) were fetched but silently discarded
- All `GetIssueWithBestContext` query paths now use `core.Issue` directly — no shadowing

## [1.4.9] - 2026-02-10

### Added

**`--project` Flag for Issues List (GitHub #12):**
- Added `--project` / `-P` flag to `issues list` command
- Accepts project name (case-insensitive) or UUID
- Server-side GraphQL filtering via `project.id.eq`
- Invalid project name shows helpful error with available projects

## [1.4.8] - 2026-02-09

### Fixed

**Update Command Hangs in Piped/Agent Contexts:**
- Fixed `linear issues update` (and `projects update`) hanging indefinitely when stdin is a pipe
- Root cause: `getDescriptionFromFlagOrStdin` auto-detected pipes via `os.Stdin.Stat()` and called `readStdin()` even when no description was requested, blocking forever on EOF
- Affected all non-terminal contexts: Claude Code, scripts, cron jobs, CI pipelines
- Fix: Stdin is now only read when explicitly requested via `-d -` flag (standard Unix convention)
- `hasStdinPipe()` removed — pipe auto-detection was the source of the bug

## [1.4.7] - 2026-02-08

### Fixed

**Project Name Resolution in Create/Update (GitHub #4):**
- Fixed `-P` / `--project` flag failing with "GraphQL Argument Validation Error" on `issues create` and `issues update`
- Issue: `linear issues create "Title" -P "My Project"` and `linear issues update CEN-123 -P "My Project"` passed the project name as a string to the GraphQL API, which expects a UUID
- Root cause: `Create` and `Update` methods passed the project value directly without resolving names to UUIDs (unlike state, labels, and cycles which already resolved correctly)
- Fix: Added `ResolveProject` resolver that converts project names to UUIDs (case-insensitive, with fuzzy matching fallback)
- UUIDs are passed through unchanged for backwards compatibility
- Example: `linear issues create "Fix bug" -P "SCWM Experiments"` now works correctly

## [1.4.6] - 2026-01-28

### Fixed

**State/Label Resolution in Search (GitHub #3):**
- Fixed `--state` and `--labels` filters failing with "GraphQL error: Argument Validation Error" on search commands
- Issue: `linear issues list --state "In Progress"` and `linear search --labels "bug"` passed raw names to the API, which expects UUIDs
- Root cause: `Search`, `SearchWithOutput`, and `searchIssues` copied state/label filters directly without resolving names to IDs (unlike `create`/`update` which already resolved correctly)
- Fix: Added name-to-UUID resolution for state and label filters in all three search methods
- `--team` flag is now required when filtering by `--state` or `--labels` (states and labels are team-scoped)
- Example: `linear issues list --state "In Progress" --team CEN` now works correctly

## [1.4.5] - 2026-01-27

### Fixed

**OAuth App "me" Resolution:**
- Fixed `--assignee me` resolving to human account owner instead of OAuth application
- Root cause: Email suffix detection was unreliable; Linear's viewer query returns inconsistent data
- Fix: Store auth mode ("user" or "agent") at login time in token file
- Agent mode: `--assignee me` uses `delegateId` (OAuth app visible in Linear)
- User mode: `--assignee me` uses `assigneeId` (personal account)
- Run `linear auth login` and select mode to activate fix

### Changed

- `linear auth status` now displays current auth mode
- `linear auth login` help text explains mode differences
- Updated README, CLAUDE.md, and `/linear` skill with auth mode documentation

## [1.4.4] - 2026-01-27

### Fixed

**OAuth Delegate Display:**
- Fixed issue where `--assignee me` for OAuth apps appeared to succeed but showed "Unassigned"
- Root cause: Linear has separate `delegate` field for OAuth apps, distinct from `assignee`
- Fix: Added `delegate` field to GraphQL queries and display logic
- Text output now shows "Delegate: AppName <email>" when delegate is set
- JSON output includes full `delegate` object with id, name, email
- When both assignee and delegate exist, assignee takes display priority

### Added

**Notifications Command:**
- New `linear notifications list` - View recent @mentions and notifications
- New `linear notifications read <id>` - Mark notification as read
- Supports `--unread` flag to filter to unread only
- Supports `--limit` flag to control number of results
- Shows notification type, related issue/project, and timestamps

### Changed

- Updated GraphQL queries: `GetIssue`, `UpdateIssue` now include `delegate` field
- Updated formatters: text and JSON renderers handle delegate display
- Added `Delegate` field to `Issue` struct in core types

## [1.4.3] - 2026-01-27

### Fixed

**OAuth Application Assignee Support:**
- Fixed `--assignee me` silently failing when authenticated as an OAuth application
- Issue: Linear uses `delegateId` for apps but `assigneeId` for humans; we only used `assigneeId`
- Fix: Auto-detect user type by email suffix (`@oauthapp.linear.app`) and use appropriate field
- Detection happens at resolution time via new `ResolvedUser` struct with `IsApplication` flag
- Applies to: `linear issues create --assignee`, `linear issues update --assignee`
- Example: `linear issues update CEN-123 --assignee me` now works for OAuth apps
- Added comprehensive test coverage for delegate vs assignee routing

### Added

**Test Coverage:**
- `resolver_test.go` - Tests for OAuth application email detection (8 test cases)
- `client_test.go` - Tests for `delegateId` in GraphQL input building (10 test cases)
- `issue_delegate_test.go` - Tests for service layer routing logic

## [1.4.2] - 2026-01-27

### Fixed

**"me" Assignee Resolution:**
- Fixed `--assignee me` not resolving to the current authenticated user
- Issue: Resolver didn't handle the special "me" value documented in help
- Fix: Added "me" handling that calls `GetViewer()` to resolve to authenticated user's ID
- Also added UUID passthrough so already-resolved IDs aren't re-resolved as names
- Example: `linear issues list --assignee me` now correctly filters your issues

## [1.4.1] - 2026-01-26

### Changed

**Priority Flag Now Accepts String Values:**
- `--priority` flag now accepts both integers (0-4) and names (none/urgent/high/normal/low)
- Example: `--priority high` instead of `--priority 2`
- Works for `create`, `update`, and `list` commands
- Backwards compatible: numeric values still work

## [1.4.0] - 2026-01-26

### Fixed

**Label Resolution for Issue Create/Update:**
- Fixed `--labels` flag failing with "Argument Validation Error" on `linear issues create` and `linear issues update`
- Issue: Labels were passed as names (e.g., "Security") but API expects UUIDs
- Root cause: Unlike states, cycles, and assignees, labels were never resolved from names to IDs
- Fix: Added `ResolveLabelIdentifier` method with full resolver infrastructure:
  - Case-insensitive label name matching
  - Team-scoped resolution (labels are team-specific)
  - Caching for performance (5-minute TTL)
  - Helpful error messages listing available labels when not found
- Example: `linear issues create "Bug fix" --team CEN --labels "Security"` now works
- Files changed: `resolver.go`, `resolver_cache.go`, `client.go`, `issue.go`, `client_interfaces.go`

## [1.3.0] - 2026-01-25

### Added

**Claude Code Task Export:**
- Added `linear tasks export` command to convert Linear issues into Claude Code task format
- Exports complete dependency tree (children + blocking relationships) recursively
- Detects and prevents circular dependencies with clear error messages
- Bottom-up hierarchy: children block parent (matches Claude task semantics)
- Files named using Linear identifiers (e.g., `CEN-123.json`) for idempotency
- Dry-run mode (`--dry-run`) for preview without writing files
- Smart verb conjugation for `activeForm` field (e.g., "Fix bug" → "Fixing bug")
- Export to any folder or directly to Claude Code session directories
- Example: `linear tasks export CEN-123 ~/.claude/tasks/<session-uuid>/`
- Perfect for integrating Linear planning with Claude Code execution

**JSON Output Support:**
- Added `--output json` flag to all list and get commands for machine-readable output
- JSON output available for: issues, cycles, projects, teams, users, search operations
- Three verbosity levels for both text and JSON:
  - `--format minimal` - Essential fields only (~50 tokens)
  - `--format compact` - Key metadata (~150 tokens, default)
  - `--format full` - Complete details with all relationships (~500 tokens)
- Examples: `linear issues list --output json`, `linear cycles analyze --output json --format full`
- Pipe-friendly: `linear issues list --output json | jq '.[] | select(.priority == 1)'`
- Perfect for automation, scripting, and integration with other tools

**Documentation:**
- Added "JSON Automation Examples" section to README with 10+ practical recipes
- Examples include: filtering with jq, counting by state, exporting to CSV, bulk processing, weekly reports
- Added comprehensive Table of Contents to README for easier navigation
- Reorganized README with clear section dividers (589 lines → well-structured)
- Added comprehensive package documentation for all internal packages

### Changed

**Code Quality:**
- Restructured helpers into specific packages (identifiers, validation, pagination)
- Implemented dependency injection pattern with service interfaces
- All services now use sub-clients directly instead of wrapper methods
- Comprehensive test coverage for task export feature (40+ test cases)
- Fixed all golangci-lint warnings (11 issues resolved)

### Fixed

**Projects List Team Filtering:**
- Implemented team filtering for `linear projects list --team` command
- Issue: Command showed warning "Team filtering for projects is not yet implemented"
- Fix: Added `ListByTeam` method that queries projects via team relationship
- Removed unpredictable "smart routing" behavior - now requires team (from flag or `.linear.yaml`)
- Behavior: flag → `.linear.yaml` → error (consistent with issues/cycles commands)
- Exception: `--mine` flag bypasses team requirement to show user's projects
- Example: `linear projects list --team CEN` shows only CEN team projects

## [1.2.3] - 2026-01-23

### Fixed

**Cycle Resolution Bug:**
- Fixed `linear issues update` failing when setting cycle with `--cycle` flag
- Issue: Command required explicit `--team` flag even when `.linear.yaml` config existed
- Root cause: Update command didn't read team context from config or extract from issue identifier
- Fix: Added proper team resolution hierarchy to match `create` command behavior:
  1. Explicit `--team` flag (allows moving issues to different teams)
  2. Default team from `.linear.yaml` config file
  3. Automatic extraction from issue identifier (e.g., CEN-4322 → CEN team)
- Example: `linear issues update CEN-4322 --cycle 66` now works without `--team` flag
- Added `--team` flag to update command for explicit team override

## [1.2.2] - 2026-01-22

### Added

**New Skill for LLMs:**
- `/linear` - Comprehensive CLI reference optimized for LLM in-context learning
  - Token-compact format designed for frequent loading by Claude Code
  - Covers all features: semantic search, dependency tracking, cycle analytics
  - Example-driven with powerful filter combinations and real-world workflows
  - Highlights semantic search capabilities and dependency management
  - Output format guidance (minimal/compact/full) for token efficiency
  - Prominent skills installation prompt
  - Replaces internal `/release` skill (moved to `.claude/skills/` for maintainer use)

### Changed

**Skill System:**
- Removed `/release` from user-installable skills (maintainer-only)
- Made `/linear` skill description more forceful: "MUST READ before using Linear commands"
- Added installation urgency prompt to encourage `linear skills install --all`

### Fixed

**Version Display:**
- Fixed goreleaser ldflags path: binaries now show correct version instead of "dev"
- Changed from `main.version` to `github.com/joa23/linear-cli/internal/cli.Version`

## [1.2.1] - 2026-01-22

### Fixed

**CRITICAL: Authentication Bug**
- Fixed token loading mismatch that caused all commands to fail after authentication
- Issue: `linear auth login` saved tokens as JSON, but all other commands tried to load them as plain strings
- Result: Every command after initial auth returned "unauthorized - token may be expired or invalid"
- Fix: Changed all commands to use `LoadTokenData()` instead of `LoadToken()`
- Affected commands: `linear init`, `linear auth status`, `linear issues`, `linear onboard`, and all others

**Duplicate Content Prevention**
- Fixed `linear init` creating duplicate Linear sections in CLAUDE.md and AGENTS.md when run multiple times
- Changed from checking for "## Linear" header to checking for unique content marker
- Now properly detects if Linear section already exists before appending

### Added

**New Skill:**
- `/release` - Pre-release checklist ensuring CHANGELOG, versions, tests, and docs are updated
  - 9-step systematic validation process
  - Catches missing CHANGELOG entries before release
  - Verifies version number consistency
  - Ensures all tests pass
  - Includes rollback procedure

**Documentation:**
- Updated CHANGELOG with complete v1.2.0 release notes (was missing in v1.2.0)
- README: Moved Homebrew installation to Quickstart for better discoverability

## [1.2.0] - 2026-01-22

### Added

**Unified Search Command:**
- `linear search` - Powerful search across all Linear entities (issues, cycles, projects, users)
- Text search: `linear search "authentication"`
- Entity type filtering: `--type issues|cycles|projects|users|all`
- Cross-entity search: `linear search "oauth" --type all`

**Dependency Filtering:**
- `--blocked-by <ID>` - Find issues blocked by a specific issue
- `--blocks <ID>` - Find issues that block a specific issue
- `--has-blockers` - Find all issues with any blockers
- `--has-dependencies` - Find issues with dependencies
- `--has-circular-deps` - Detect circular dependency chains
- `--max-depth <n>` - Filter by dependency chain depth

**New Skill:**
- `/link-deps` - Comprehensive skill for discovering and linking dependencies across backlog
  - Systematic discovery process with 4 discovery patterns
  - Example workflow for 100+ issue backlogs
  - Complete command reference for discovery and linking
  - Best practices and anti-patterns

**Enhanced Documentation:**
- README: Added search section with 8+ examples
- CLAUDE.md: Search best practices and workflow patterns
- All skills updated to reference search commands
- Enhanced `--help` output with use cases and detailed filter descriptions

### Changed

**Skills Updated:**
- `/prd` - Now searches for existing work before creating tickets
- `/triage` - Uses search to find blocked work
- `/deps` - Added discovery commands section
- All skills include cross-references to search functionality

**Search Integration:**
- Comprehensive help text with 4 use cases
- Discovery patterns documented across all skills
- Weekly unblocking routine recommended

### Fixed
- Token sanitization for OAuth tokens (added Bearer prefix validation)
- Invalid Authorization header issues
- Missing flags on various commands

## [1.1.1] - 2026-01-22

### Changed

- Documented all issue flags and file attachment capabilities (--attach, --due, --title)

## [1.1.0] - 2026-01-22

### Added

**Automatic OAuth Token Refresh:**
- Proactive refresh: Tokens automatically refresh 5 minutes before expiration
- Reactive refresh: Automatic retry with fresh token on 401 errors
- Thread-safe: Double-checked locking prevents concurrent refresh storms
- Backward compatible: Legacy tokens (pre-October 2025) continue to work unchanged

### Fixed

- Force re-authorization for agent mode OAuth
- Added troubleshooting documentation for agent mode re-authentication

## [1.0.2] - 2026-01-22

### Added

- Initial CHANGELOG.md following Keep a Changelog format
- Documentation-only release (binaries identical to v1.0.1)

## [1.0.1] - 2026-01-21

### Added
- `--version` flag to display version information
- Version is auto-generated from git tags during build
- Comprehensive OAuth setup documentation for agent mode
- Specific callback URL guidance (`http://localhost:3000/oauth-callback` for agents)

### Fixed
- **Critical**: GraphQL pagination query error (removed invalid `totalCount` field from IssueConnection)
- Users can now run `linear issues list` without HTTP 400 errors

### Changed
- Removed "MCP server" references from all user-facing text
- Updated authentication prompts to say "automation, bots" instead of "MCP server"
- Changed onboard command title from "Light Linear MCP" to "Linear CLI"
- Updated README with correct Homebrew installation instructions
- Updated manual download URLs to use tar.gz archives

## [1.0.0] - 2026-01-20

### Initial Release

A token-efficient CLI for Linear.

#### Features

**CLI Commands:**
- `linear auth` - OAuth2 authentication (login, logout, status)
- `linear issues` - Full issue management (list, get, create, update, comment, reply, react)
- `linear projects` - Project management (list, get, create, update)
- `linear cycles` - Cycle management and velocity analytics
- `linear teams` - Team info, labels, workflow states
- `linear users` - User listing and lookup
- `linear deps` - Dependency graph visualization
- `linear skills` - Claude Code skill installation

**Key Capabilities:**
- Human-readable identifiers (TEST-123, not UUIDs)
- Token-efficient ASCII output format
- OAuth2 authentication with secure local storage
- Cycle velocity analytics with recommendations
- Comment threading and emoji reactions
- Issue dependency tracking

#### Platform Support

- macOS (Apple Silicon and Intel)
- Linux (64-bit)
- Windows (64-bit)

[Unreleased]: https://github.com/joa23/linear-cli/compare/v1.10.0...HEAD
[1.10.0]: https://github.com/joa23/linear-cli/compare/v1.9.1...v1.10.0
[1.9.1]: https://github.com/joa23/linear-cli/compare/v1.9.0...v1.9.1
[1.9.0]: https://github.com/joa23/linear-cli/compare/v1.8.1...v1.9.0
[1.6.1]: https://github.com/joa23/linear-cli/compare/v1.6.0...v1.6.1
[1.6.0]: https://github.com/joa23/linear-cli/compare/v1.5.0...v1.6.0
[1.5.0]: https://github.com/joa23/linear-cli/compare/v1.4.9...v1.5.0
[1.4.9]: https://github.com/joa23/linear-cli/compare/v1.4.8...v1.4.9
[1.4.8]: https://github.com/joa23/linear-cli/compare/v1.4.7...v1.4.8
[1.4.7]: https://github.com/joa23/linear-cli/compare/v1.4.6...v1.4.7
[1.4.6]: https://github.com/joa23/linear-cli/compare/v1.4.5...v1.4.6
[1.4.5]: https://github.com/joa23/linear-cli/compare/v1.4.4...v1.4.5
[1.4.4]: https://github.com/joa23/linear-cli/compare/v1.4.3...v1.4.4
[1.4.3]: https://github.com/joa23/linear-cli/compare/v1.4.2...v1.4.3
[1.4.2]: https://github.com/joa23/linear-cli/compare/v1.4.1...v1.4.2
[1.4.1]: https://github.com/joa23/linear-cli/compare/v1.4.0...v1.4.1
[1.4.0]: https://github.com/joa23/linear-cli/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/joa23/linear-cli/compare/v1.2.3...v1.3.0
[1.2.3]: https://github.com/joa23/linear-cli/compare/v1.2.2...v1.2.3
[1.2.2]: https://github.com/joa23/linear-cli/compare/v1.2.1...v1.2.2
[1.2.1]: https://github.com/joa23/linear-cli/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/joa23/linear-cli/compare/v1.1.1...v1.2.0
[1.1.1]: https://github.com/joa23/linear-cli/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/joa23/linear-cli/compare/v1.0.2...v1.1.0
[1.0.2]: https://github.com/joa23/linear-cli/compare/v1.0.1...v1.0.2
[1.0.1]: https://github.com/joa23/linear-cli/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/joa23/linear-cli/releases/tag/v1.0.0
