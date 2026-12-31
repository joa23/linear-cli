# Linear CLI

## Why Linear CLI?

**The economics of code have changed.** A decade ago, a line of production code cost [$15-50 to write](https://wiki.c2.com/?CostOfLineOfCode). Today, AI coding assistants generate code for pennies. This explosion in code generation creates a new bottleneck: **coordination**.

Agentic coding works brilliantly for individual developers. But scaling it to teams—where multiple agents, human developers, and product managers collaborate—remains unsolved.

Linear CLI bridges this gap:

- **For agentic coding**: Agents read and update Linear issues as they work, maintaining shared state across your entire team
- **For agentic product management**: AI assistants can search, triage, and analyze your backlog alongside human PMs
- **For hybrid teams**: Human and AI contributors work from the same source of truth

Linear becomes the coordination layer—tracking what's planned, what's in progress, and what's done—while agents and humans focus on building.

---

## Quickstart

Install with Homebrew:

```bash
brew tap joa23/linear-cli https://github.com/joa23/linear-cli
brew install linear-cli
```

Then configure in 3 steps:

```bash
# 1. Authenticate
linear auth login

# 2. Initialize your project (select default team)
linear init

# 3. Install Claude Code skills (optional but recommended)
linear skills install --all
```

Or use a personal API key directly (no OAuth login required):
```bash
export LINEAR_API_KEY=lin_api_your_token_here
```

You're ready! Try:
```bash
linear issues list
linear issues create "My first issue" --team YOUR-TEAM
```

### Updating

Already installed? Update to the latest version:

```bash
brew upgrade linear-cli
```

If you encounter issues after updating, try re-authenticating:
```bash
linear auth logout
linear auth login
```

The CLI checks for a new version once a day and prints a short notice on stderr. To turn this off, set `LINEAR_NO_UPDATE_CHECK=1`.

**Other installation methods:** See [Installation](#installation) below for manual download options.

**Authentication setup:** See [Authentication](#authentication) for OAuth configuration details.

---

## Table of Contents

- [Why Linear CLI?](#why-linear-cli)
- [Quickstart](#quickstart)
  - [Updating](#updating)
- [Installation](#installation)
- [Authentication](#authentication)
- [CLI Commands](#cli-commands)
  - [Output Formats & JSON](#output-formats)
  - [JSON Automation Examples](#json-automation-examples)
  - [Claude Code Task Export](#claude-code-task-export)
  - [Issues](#issues)
  - [Search](#search)
  - [Dependencies](#dependencies)
  - [Projects](#projects)
  - [Documents](#documents)
  - [Cycles](#cycles)
  - [Teams](#teams)
  - [Labels](#labels)
  - [Users](#users)
  - [Claude Code Skills](#claude-code-skills)
- [Cycle Analytics](#cycle-analytics)
- [Configuration](#configuration)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [License](#license)

---

> **Token-efficient CLI for [Linear](https://linear.app).** Human-readable identifiers ("TEST-123" not UUIDs), smart caching, and ASCII output—90% fewer tokens than alternatives.

---

## Installation

### Homebrew (Recommended)

```bash
brew tap joa23/linear-cli https://github.com/joa23/linear-cli
brew install linear-cli
```

### Manual Download

**macOS:**
```bash
# Apple Silicon
curl -L https://github.com/joa23/linear-cli/releases/latest/download/linear-darwin-arm64.tar.gz | tar -xz
chmod +x linear

# Intel
curl -L https://github.com/joa23/linear-cli/releases/latest/download/linear-darwin-amd64.tar.gz | tar -xz
chmod +x linear
```

**Linux:**
```bash
curl -L https://github.com/joa23/linear-cli/releases/latest/download/linear-linux-amd64.tar.gz | tar -xz
chmod +x linear
```

### Build from Source

```bash
git clone https://github.com/joa23/linear-cli.git
cd linear-cli
make build
```

---

## Authentication

```bash
linear auth login
```

If you already have a personal API token, you can skip OAuth login and set:
```bash
export LINEAR_API_KEY=lin_api_your_token_here
```

You'll be prompted to choose an authentication mode:

**Personal Use** - Authenticate as yourself
- Your actions appear under your Linear account
- `--assignee me` means you
- For personal task management

**Agent/App** - Authenticate as an agent
- Agent appears as a separate entity in Linear
- `--delegate me` means the agent
- Requires admin approval to install
- Agent can be @mentioned and delegated issues
- For automation, bots, and integrations

### OAuth Setup

#### Personal Mode Setup

During login, you'll be prompted for:

1. **OAuth callback port** (default: 37412)
   - Press Enter to use default, or specify a custom port
   - The wizard shows you the callback URL to configure

2. **Create an OAuth app in Linear:**
   - Go to Linear → Settings → API → OAuth Applications → New
   - Set callback URL: `http://localhost:YOUR_PORT/oauth-callback`
   - Copy the Client ID and Secret

3. **Enter credentials** when prompted

Credentials (including port) are saved to `~/.config/linear/config.yaml`.

#### Agent Mode Setup

This makes an agent your only login. To use several agents, or an agent next to your own login, see [Many agents on one computer](#many-agents-on-one-computer).

For agent/automation use (bots, CI/CD, integrations):

1. **Create an OAuth app in Linear:**
   - Go to Linear → Settings → API → OAuth Applications → New
   - Name: `linear-cli-agent` (or your preferred name)
   - **Callback URL: `http://localhost:3000/oauth-callback`**
   - Actor: Application (not User)
   - Click "Create"

2. **Save your credentials:**
   - **Client ID**: Copy and save this (you'll need it for login)
   - **Client Secret**: Copy and save this immediately (shown only once)
   - Store these securely - you'll need them to authenticate

3. **Authenticate:**
   ```bash
   linear auth login
   # Select "Agent/App" mode
   # Enter port: 3000
   # Enter Client ID and Secret when prompted
   ```

4. **Admin approval required:**
   - After authentication, a Linear admin must approve the app installation
   - Go to Linear → Settings → Installed Applications
   - Approve the pending installation

Once approved, the agent can be @mentioned and delegated issues.

### Many agents on one computer

Each agent has its own login, so its comments and changes show under its own name in Linear. Store as many as you want.

**Once per agent:**

1. In Linear, create an app (Settings → API → OAuth Applications → New). Fill in only the application name, which is the agent's name, and the developer name. The callback URL can stay empty.
2. Turn on "Client credentials" in the same form. Leave "Public" and "Webhooks" off. A workspace admin may have to approve the app.
3. The agent sees public teams. Give it access to private teams in Linear if it needs them.
4. Store the login. This needs no browser:
   ```bash
   linear auth login --agent builder
   ```
   It asks for the client ID, the client secret, and the person who owns the agent's issues.

**Then select an agent**, in this order of priority:

```bash
linear issues list --delegate me --agent builder   # 1. For one command
export LINEAR_AGENT=builder                        # 2. For one terminal
                                                   # 3. For one folder: "agent: builder" in .linear.yaml
linear issues list --agent none                    # Your own login, whatever is selected
```

Run one Claude Code session per agent:

```bash
LINEAR_AGENT=builder claude     # Terminal 1: "Pull your tickets"
LINEAR_AGENT=reviewer claude    # Terminal 2: "Pull your tickets"
```

An unknown agent name is an error. The CLI never falls back to your own login. When an agent is selected, `LINEAR_API_KEY`, `LINEAR_CLIENT_ID` and `LINEAR_CLIENT_SECRET` are ignored.

Agent settings, including the client secret, are in `~/.config/linear/config.yaml`. Only your user can read this file.

### Several Workspaces

Each workspace needs its own Linear app, because an app belongs to one workspace.

```bash
linear auth login --workspace personal             # Store a login; opens the browser
linear issues list --team HOME --workspace personal
export LINEAR_WORKSPACE=personal                   # For one terminal
linear init --workspace personal                   # For one folder: writes "workspace: personal" to .linear.yaml
linear issues list --workspace none                # Your default login
```

An unknown workspace name is an error. An agent has its own workspace, so select an agent or a workspace, not both.
When a workspace is selected, `LINEAR_API_KEY`, `LINEAR_CLIENT_ID` and `LINEAR_CLIENT_SECRET` are ignored.

Settings and logins are in `~/.config/linear`, or in `$XDG_CONFIG_HOME/linear` if you set that variable.

### Other Auth Commands

```bash
linear auth status   # Check login status and auth mode
linear auth logout   # Remove credentials
linear auth list     # List stored agents and workspaces (never shows secrets)
```

The status command shows your current auth mode:
```
✅ Logged in to Linear
User: Your Name (email@example.com)
Mode: Agent (--delegate me means this agent)
```

---

## CLI Commands

### Output Formats

All list and get commands support two output formats:

**Text Output (default)**: Token-efficient ASCII format optimized for LLMs
```bash
linear issues get ENG-123
linear issues list --team ENG
```

**JSON Output**: Machine-readable format for scripting and automation
```bash
linear issues get ENG-123 --output json
linear issues list --team ENG --output json
```

**Verbosity Levels**: Control detail level with `--format`
- `minimal` - Essential fields only (~50 tokens/issue)
- `compact` - Key metadata (~150 tokens/issue, default)
- `full` - Complete details (~500 tokens/issue)

**Examples:**
```bash
# Minimal JSON for quick parsing
linear issues list --format minimal --output json

# Full detail as text (default)
linear issues get ENG-123 --format full

# Pipe JSON to jq for filtering
linear issues list --output json | jq '.[] | select(.priority == 1)'

# Export all high-priority issues to file
linear issues list --priority 1 --output json > high-priority.json
```

All commands support both flags:
- **Issues**: `list`, `get`
- **Cycles**: `list`, `get`, `analyze`
- **Projects**: `list`, `get`
- **Teams**: `list`, `get`, `labels`, `states`
- **Labels**: `list`
- **Users**: `list`, `get`, `me`
- **Search**: all search operations

### JSON Automation Examples

Powerful recipes for scripting and automation:

```bash
# Get all urgent issues and extract just identifiers
linear issues list --priority 1 --output json | jq -r '.[].identifier'

# Find all issues in a project
linear issues list --team ENG --output json | \
  jq '.[] | select(.projectName == "Q1 Release")'

# Count issues by state
linear issues list --team ENG --output json | \
  jq 'group_by(.state) | map({state: .[0].state, count: length})'

# Get all unassigned high-priority issues
linear issues list --priority 2 --output json | \
  jq '.[] | select(.assignee == null) | {identifier, title, state}'

# Export cycle velocity data to CSV
linear cycles analyze --team ENG --output json | \
  jq -r '.cycles[] | [.number, .completedPoints, .plannedPoints] | @csv'

# Find all issues created in the last 7 days
linear issues list --team ENG --output json | \
  jq --arg date "$(date -u -v-7d +%Y-%m-%d)" \
  '.[] | select(.createdAt >= $date) | {identifier, title, createdAt}'

# Bulk update: Get all backlog items for processing
BACKLOG_IDS=$(linear search --state Backlog --team ENG --output json | jq -r '.[].identifier')
for id in $BACKLOG_IDS; do
  echo "Processing $id..."
  # Add your automation here
done

# Generate weekly status report
cat << 'EOF' > weekly-report.sh
#!/bin/bash
TEAM="ENG"
echo "=== Weekly Status Report ==="
echo ""
echo "High Priority In Progress:"
linear issues list --team $TEAM --priority 1 --state "In Progress" --output json | \
  jq -r '.[] | "  - \(.identifier): \(.title) (@\(.assignee // "unassigned"))"'
echo ""
echo "Blocked Issues:"
linear search --has-blockers --team $TEAM --output json | \
  jq -r '.[] | "  - \(.identifier): \(.title)"'
EOF
chmod +x weekly-report.sh
```

**Pro tip**: Combine with watch for live monitoring:
```bash
# Monitor high-priority issues every 30 seconds
watch -n 30 "linear issues list --priority 1 --output json | jq '.[] | {id: .identifier, title: .title, state: .state}'"
```

### Claude Code Task Export

Export Linear issues to Claude Code task format for seamless integration between planning and execution:

```bash
# Export single issue and its dependencies
linear tasks export CEN-123 ./my-tasks/

# Export directly to Claude Code session
linear tasks export CEN-123 ~/.claude/tasks/a5721284-f64e-4705-8983-b7d6c4e032aa/

# Preview without writing files
linear tasks export CEN-123 ./my-tasks/ --dry-run
```

**Features:**
- **Recursive export**: Automatically includes children and blocking dependencies
- **Circular dependency detection**: Errors if cycles detected (e.g., A→B→A)
- **Bottom-up hierarchy**: Children block parent (matches Claude task semantics)
- **Idempotent**: Files named `{identifier}.json` (e.g., `CEN-123.json`) for safe re-export
- **Smart formatting**: Converts titles to present continuous (e.g., "Fix bug" → "Fixing bug")

**Output format** (matches Claude Code schema):
```json
{
  "id": "CEN-123",
  "subject": "Implement OAuth authentication",
  "description": "**Linear Issue:** CEN-123\n\n[Full description]...\n\n---\n**State:** In Progress\n**Priority:** 1\n**Assignee:** Stefan",
  "activeForm": "Implementing OAuth authentication",
  "status": "pending",
  "blocks": [],
  "blockedBy": ["CEN-124", "CEN-125"]
}
```

**Workflow:**
1. Plan work in Linear (issues, dependencies, estimates)
2. Export to Claude Code: `linear tasks export EPIC-100 ~/.claude/tasks/<session>/`
3. Claude Code loads tasks and executes in dependency order
4. Update Linear as work progresses

**For Claude Code Agents:**

Claude can export tasks directly to its own session by discovering its session ID from the transcript path:

```bash
# Claude discovers its session ID from hook input or transcript path
# Example: ~/.claude/projects/.../e162ccc7-f5a5-4328-b173-20ab7a0d13c5.jsonl
# Session ID: e162ccc7-f5a5-4328-b173-20ab7a0d13c5

# Export tasks to current session
linear tasks export CEN-123 ~/.claude/tasks/e162ccc7-f5a5-4328-b173-20ab7a0d13c5/

# Tasks immediately appear in Claude's task system
# Use TaskList, TaskGet, TaskUpdate to manage exported work
```

**Autonomous Workflows (Ralph Loop Integration):**

The Ralph Loop pattern enables continuous autonomous execution. Combine Linear task export with Claude Code stop hooks for fully autonomous development cycles:

```json
{
  "hooks": {
    "Stop": [{
      "hooks": [{
        "type": "command",
        "command": "linear tasks export $(linear issues list --assignee me --state 'In Progress' --format minimal --output json | jq -r '.[0].identifier' 2>/dev/null) ~/.claude/tasks/$CLAUDE_SESSION_ID/ 2>/dev/null || true"
      }]
    }]
  }
}
```

This creates a self-sustaining loop:
1. Claude completes current tasks
2. Stop hook triggers, exports next Linear issue to task queue
3. Claude picks up the new task and continues working
4. Repeat indefinitely until backlog is clear

Memory persists in git commits and Linear updates, not LLM context. Each iteration starts fresh with clean context but full awareness of completed work through file system state.

**Rita Vrataski Loop (Context-Preserving Alternative):**

Traditional Ralph Loops restart the CLI each iteration, losing session context. Task Injection keeps Claude in the same session indefinitely - the CLI exports issues directly into Claude's task folder, and Claude picks them up immediately without restart.

```bash
#!/bin/bash
# Vrataski Loop - continuous autonomous execution with context preservation
SESSION=~/.claude/tasks/$CLAUDE_SESSION_ID

while true; do
  # Get next To Do issue assigned to me
  ISSUE=$(linear issues list --assignee me --state "To Do" --limit 1 --output json | jq -r '.[0].identifier')
  [ -z "$ISSUE" ] && { sleep 60; continue; }

  # Move to In Progress and export to Claude
  linear issues update $ISSUE --state "In Progress"
  linear tasks export $ISSUE $SESSION

  # Wait for all tasks to complete (check task folder for pending tasks)
  while true; do
    PENDING=$(grep -l '"status": "pending"' $SESSION/*.json 2>/dev/null | wc -l)
    [ "$PENDING" -eq 0 ] && break
    sleep 10
  done

  # All tasks done - inject "create PR" task
  echo '{"id":"create-pr","subject":"Create PR for '$ISSUE'","status":"pending"}' > $SESSION/create-pr.json

  # Wait for PR task to complete
  while grep -q '"status": "pending"' $SESSION/create-pr.json 2>/dev/null; do
    sleep 10
  done

  # Update Linear and continue to next issue
  linear issues update $ISSUE --state "Done"
done
```

This pattern enables:
- **Context preservation**: Claude stays in the same session across the entire backlog
- **Prefix/postfix tasks**: Inject "create worktree" before work, "create PR" after
- **Agent farming**: Multiple scripts can write to the task folder, coordinating work for one or more Claude sessions
- **Linear as state machine**: External coordination layer - scripts inject, Claude executes

### Assign and delegate

An issue has two roles, as in Linear:

- **Assignee** - a person, who owns the issue
- **Delegate** - an agent, who does the work

```bash
linear issues assign ENG-123 anna@example.com   # Set the owner ('none' removes the owner)
linear issues delegate ENG-123 builder          # Set the agent ('none' removes the agent)

linear issues list --assignee me                # Issues you own
linear issues list --delegate builder           # Issues an agent works on
linear issues create "Fix login" --assignee me --delegate builder
```

`--assignee` and `--delegate` work on `issues list`, `issues create`, `issues update` and `search`.

- `assign` never changes the agent. `delegate` never replaces an existing owner.
- If you delegate an issue that has no owner, you become the owner. If an agent does it, the owner is the person configured for that agent.
- `me` is the current login: `--assignee me` for a person, `--delegate me` for an agent.

### Issues

```bash
# Basic operations
linear issues list                           # List issues in your team
linear issues get ENG-123                    # Get issue details

# Filter by project
linear issues list --project "Q1 Release"    # Filter by project name or UUID
linear search "auth" --project "Q1 Release"  # Works with search too
linear deps --team ENG --project "Q1 Release" # Works with deps too

# Filter by state (comma-separated)
linear issues list --state "Backlog,Todo,In Progress" --team ENG

# Filter by creation date
linear issues list --created-since 7d              # created in the last 7 days (also 24h, 2w)
linear issues list --created-after 2026-01-01      # ISO-8601 lower bound
linear issues list --created-before 2026-03-31     # ISO-8601 upper bound
linear issues list --completed-after 2026-03-01    # Closed since then (also --completed-before)

# More results: a list that has more shows the value for --after
linear issues list                           # First 10 issues (default)
linear issues list --limit 50                # Up to 250
linear issues list --limit 50 --after <cursor>  # The next page

# Sorting (newest first)
linear issues list --sort created
linear issues list --sort updated

# Create with full context
linear issues create "Implement OAuth2 login" \
  --team ENG \
  --project "Q1 Auth Revamp" \
  --state "In Progress" \
  --priority 2 \
  --assignee me \
  --estimate 5 \
  --cycle current \
  --labels "backend,security" \
  --due 2026-03-31

# Create sub-issue with dependencies
linear issues create "Add Google OAuth provider" \
  --team ENG \
  --parent ENG-100 \
  --blocked-by ENG-99 \
  --depends-on ENG-98,ENG-97

# Update multiple fields at once
linear issues update ENG-123 \
  --title "Updated: OAuth login implementation" \
  --state Done \
  --assignee alice \
  --priority 1 \
  --labels "urgent,hotfix" \
  --due 2026-02-15

# Manage dependencies
linear issues update ENG-102 --blocked-by ENG-101
linear issues update ENG-103 --depends-on ENG-100,ENG-101

# File attachments
linear issues create "UI Bug" --team ENG --attach /tmp/screenshot.png
linear issues create "Bug report" --team ENG --attach img1.png --attach img2.png
linear issues update ENG-123 --attach /tmp/additional-context.png
linear issues comment ENG-123 --body "Here's the screenshot:" --attach /tmp/bug.png

# Piping content (powerful!)
cat .claude/plans/feature-plan.md | linear issues create "Implementation plan" --team ENG -d -
cat prd.md | linear issues create "Feature: OAuth" --team ENG --description -
cat bug-report.txt | linear issues comment ENG-123 --body -
cat response.md | linear issues reply ENG-123 comment-id --body -

# Export a ticket into an LLM-ready folder (description + comments + downloaded attachments)
linear issues export ENG-123 ./export      # writes ./export/ENG-123.md + ./export/assets/

# Worktree/branch slug (lowercase, underscore-separated, capped at 60 chars)
linear issues slug ENG-123                  # -> eng-123_fix_the_login_bug
git worktree add "../$(linear issues slug ENG-123)"
```

### Search

Powerful unified search with dependency filtering:

```bash
# Basic text search
linear search "authentication"

# Search with standard filters
linear search --state "In Progress" --priority 1 --team ENG

# Find issues blocked by a specific issue
linear search --blocked-by ENG-123

# Find all issues with blockers (useful for unblocking work)
linear search --has-blockers --team ENG

# Find issues in circular dependencies
linear search --has-circular-deps --team ENG

# Combine text search with dependency filters
linear search "auth" --has-blockers --priority 1

# Cross-entity search (issues, cycles, projects, users)
linear search "oauth" --type all
```

**Dependency Filters:**
- `--blocked-by <ID>` - Find issues blocked by a specific issue
- `--blocks <ID>` - Find issues that block a specific issue
- `--has-blockers` - Find issues with any blockers
- `--has-dependencies` - Same as `--has-blockers`
- `--has-circular-deps` - Find circular dependency chains
- `--max-depth <n>` - Leave out issues that start a chain of more than n blocked issues

The `--has-*` and `--max-depth` filters look at open work only: a finished or canceled issue does not block anything. `--blocked-by` and `--blocks` list all linked issues.

**Entity Types:**
- `issues` (default) - Full issue filtering
- `cycles` - Search cycles
- `projects` - Search projects
- `users` - Search team members
- `all` - Cross-entity search

### Dependencies

Visualize and manage issue dependencies:

```bash
# ASCII dependency tree for single issue
linear deps ENG-100

# All dependencies for a team
linear deps --team ENG
```

Output:
```
DEPENDENCY GRAPH: ENG-100
══════════════════════════════════════════════════
ENG-100 User Authentication Epic
├─ ENG-101 [In Progress] Login flow
│  ├─ ENG-103 [Todo] OAuth integration
│  │     → blocks: ENG-105, ENG-106
│  └─ ENG-104 [Todo] Session management
│        → blocks: ENG-107
├─ ENG-102 [Blocked] Logout flow
│     ← blocked by: ENG-101
└─ ENG-105 [Blocked] Token refresh
      ← blocked by: ENG-103
──────────────────────────────────────────────────
6 issues, 5 dependencies, 0 cycles

⚠ Circular dependency detected:
  ENG-201 → ENG-202 → ENG-201
```

### Comments & Reactions

```bash
linear issues comment ENG-123 --body "Fixed!"
linear issues comment ENG-123 --body "Screenshot attached:" --attach /tmp/fix.png
linear issues comments ENG-123               # List comments (--output json for scripts)
linear issues update ENG-123 --parent none   # Clear a field: also --cycle, --project, --due
linear issues reply ENG-123 <id> --body "Thanks!"
linear issues react ENG-123 👍               # Add reaction
```

### Projects

```bash
linear projects list
linear projects list --mine                  # Your projects only
linear projects get PROJECT-ID
linear projects create "Q1 Release" --team ENG
linear projects update PROJECT-ID --state "In Progress"          # Status name
linear projects list --status "In Progress,Paused"
cat spec.md | linear projects update PROJECT-ID --content -      # The document (no limit)
linear projects update PROJECT-ID --description "One line"       # Below the title, max 255
linear projects comment "Q1 Release" --body "Design is ready"
linear projects comment "Q1 Release" --update --health at-risk --body "Waiting for the API"
linear projects updates "Q1 Release"               # Status updates (also: comments)
linear projects link "Q1 Release" https://example.com/design --title "Design"
linear projects links "Q1 Release"

# Milestones of a project
linear milestones list --project "Q1 Release"
linear milestones create "Beta" --project "Q1 Release" --target-date 2026-08-01
linear issues update ENG-123 --milestone Beta      # Or 'none'
linear issues list --project "Q1 Release" --milestone Beta
```

### Documents

Long-form markdown (specs, PRDs, runbooks) attached to a project, an issue, or a team.
References accept a UUID, a slug, or the full Linear document URL.

```bash
linear documents list                        # Whole workspace, newest first
linear documents list --project "Platform" --team ENG
linear documents list --issue ENG-123
linear documents list --team ENG --query "runbook"
linear documents list --output json

linear documents get my-spec-abc123def456    # Full content (slug from the URL)
linear documents get https://linear.app/acme/document/my-spec-abc123def456
linear documents get my-spec-abc123def456 --format compact   # Metadata only

# Create — exactly one parent: --project, --issue, or --team (default from .linear.yaml)
linear documents create --title "API Spec" --project "Platform" --content-file spec.md
cat notes.md | linear documents create --title "Notes" --issue ENG-123 --content -
linear documents create --title "Team Charter" --team ENG --content "# Charter"

linear documents update my-spec-abc123def456 --title "API Spec v2"
linear documents update my-spec-abc123def456 --content-file spec.md
linear documents update my-spec-abc123def456 --project "Other"   # Move to another parent
linear documents delete my-spec-abc123def456                      # Moves to trash
```

> **Note:** `documents list` never returns bodies (they can be large). Use `documents get` for content. Alias: `docs`.

### Cycles

```bash
linear cycles list --team ENG
linear cycles list --team ENG --active
linear cycles get CYCLE-ID
linear cycles analyze --team ENG --count 10  # Velocity analytics
```

### Teams

```bash
linear teams list
linear teams get ENG
linear teams labels ENG                      # Team labels
linear teams states ENG                      # Workflow states
```

### Labels

```bash
linear labels list --team ENG               # List all labels (with IDs)
linear labels list --team ENG --output json  # JSON output

# Create, update, delete (requires user auth, not agent/app)
linear labels create "needs-review" --team ENG --color "#ff0000" --description "PR needs review"
linear labels update LABEL-UUID --name "needs-code-review" --color "#ff6600"
linear labels delete LABEL-UUID
```

> **Note:** Label mutations (create/update/delete) require user authentication. OAuth app actors cannot manage labels due to Linear workspace permissions. Use `linear auth login` as a user.

### Users

```bash
linear users list
linear users list --team ENG
linear users get USER-ID
linear users me                              # Current user
```

### Claude Code Skills

Install productivity skills for agentic workflows:

```bash
linear skills list              # Show available skills
linear skills install --all     # Install all skills
linear skills install prd       # Install specific skill
```

Available skills:
- `/linear` - Complete CLI reference for LLMs (semantic search, dependencies, cycle analytics)
- `/prd` - Create agent-friendly tickets with success criteria
- `/triage` - Analyze and prioritize backlog
- `/cycle-plan` - Plan cycles using velocity data
- `/retro` - Generate sprint retrospective analysis
- `/deps` - Analyze dependency chains
- `/link-deps` - Discover and link related issues as dependencies

---

## Cycle Analytics

Analyze team performance:

```bash
linear cycles analyze --team ENG --count 10
```

Output includes:
- **Velocity**: Average points completed per cycle
- **Completion Rate**: Percentage of scoped work completed
- **Scope Creep**: Work added mid-cycle
- **Recommendations**: Data-driven scope suggestions

---

## Configuration

### Global (OAuth credentials)

Stored in `~/.config/linear/`:

```
~/.config/linear/
├── config.yaml    # OAuth credentials
└── token          # Access token
```

### Per-project (`.linear.yaml`)

Created by `linear init` in your project root. Sets defaults so you don't need `--team` and `--project` on every command:

```yaml
# .linear.yaml
team: CEN              # required — set by 'linear init'
project: my-project    # optional — default for --project flag
```

Resolution order for both `--team` and `--project`:
1. Explicit flag (`--team CEN`, `--project "My Project"`)
2. Default from `.linear.yaml`
3. Error (team) or no filter (project)

The file is searched up the directory tree, so it works from subdirectories.

---

## Troubleshooting

### "cannot be opened" on macOS
Right-click → Open → Click "Open" in security dialog.

### Re-authenticating Agent Mode (Already Installed App)

If you've previously installed the app in agent mode and need to re-authenticate, you'll see "This app is already installed" with no authorize button. To fix this:

1. **Go to Linear → Settings → Installed Applications**
2. **Find your OAuth app** (match the Client ID you're using)
3. **Click "Manage"** → then click **"Revoke Access"**
4. **Run `linear auth login`** again and select agent mode
5. Click "Install" when the authorization screen appears

This generates a new authorization token while keeping the app installed.

### Authentication Issues
```bash
ls -la ~/.config/linear/   # Check config exists
linear auth login          # Re-authenticate
```

---

## Development

```bash
make build    # Build bin/linear
make test     # Run tests
make clean    # Clean build artifacts
```

### Project Structure

```
cmd/
  linear/              # CLI entry point
internal/
  cli/                 # CLI commands (Cobra)
  config/              # Configuration
  format/              # ASCII formatting
  linear/              # Linear GraphQL client
  oauth/               # OAuth2 flow
  service/             # Business logic
  skills/              # Claude Code skills
  token/               # Token storage
```

## License

MIT License - see [LICENSE](LICENSE) file.
