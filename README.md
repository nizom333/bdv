**English** · [Русский](README.ru.md) · [Oʻzbekcha](README.uz.md)

# bdv

**bdv is a fast, minimal terminal UI (TUI) viewer for the [beads](https://github.com/steveyegge/beads) (`bd`) issue tracker: watch the task tree that you and your AI coding agents (Claude Code, Codex, Cursor and others) keep in beads, live, from a second terminal.**

[![CI](https://github.com/nizom333/bdv/actions/workflows/ci.yml/badge.svg)](https://github.com/nizom333/bdv/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/nizom333/bdv)](https://github.com/nizom333/bdv/releases/latest)
[![Go version](https://img.shields.io/github/go-mod/go-version/nizom333/bdv)](go.mod)
[![License: MIT](https://img.shields.io/github/license/nizom333/bdv)](LICENSE)
[![Go Report Card](https://goreportcard.com/badge/github.com/nizom333/bdv)](https://goreportcard.com/report/github.com/nizom333/bdv)

```text
demo-app    Tasks   Specs 2

╭─ ◆ Tasks (10) ─ ◐ 2 ○ 8 ⊘ 2 ──────────╮╭─ demo-app-k3f ──────────────────────────────────────────────╮
│ ▾ P0 · critical · 1                   ││ Checkout flow                                               │
│     ○ x2b Prices rounded wrong for JPY││ ─────────────────────────────────────────────────────────── │
│ ▾ P1 · high · 7                       ││ Status     IN PROGRESS    Priority  P1 · high               │
│   ▾ ◐ k3f Checkout flow               ││ Type      epic                                              │
│   ├── ◐ k3f.2 Payment provider integr…││ Labels    shop · payments                                   │
│   ├── ○ P2 k3f.3 ⊘ Order confirmation…││ Created   2026-11-18      Updated   2026-11-20              │
│   └── ○ P2 k3f.4 ⊘ Retry failed payme…││                                                             │
│   ▾ ○ p7a Product search              ││ Description ─────────────────────────────────────────────── │
│   ├── ○ p7a.1 Search index for produc…││ Customers can pay for the cart in one step.                 │
│   └── ○ P2 p7a.2 Typo-tolerant queries││                                                             │
│ ▾ P3 · low · 1                        ││ • Card payments through the payment provider                │
│     ○ m4e Upgrade Go toolchain        ││ • Order confirmation email                                  │
│ ▾ P4 · backlog · 1                    ││ • Retry on network errors                                   │
│     ○ q8r Dark mode for admin panel   ││                                                             │
│                                       ││ ## Out of scope                                             │
│                                       ││                                                             │
│                                       ││ Gift cards and split payments.                              │
│                                       ││                                                             │
│                                       ││ Children ────────────────────────────────────────────────── │
╰───────────────────────────────────────╯╰─────────────────────────────────────────────────────────────╯
updated 02:11:12                                                [ ] tabs · / search · m comment · ? help
```

The top line shows the project name and the tabs (and the queue, if one runs); the task counts by status are in the title of the task list (`◐ 2 in progress · ○ 85 open · ⊘ 29`; what does not fit in words is shown as icons, and `?` explains the icons). Below them, the task tree built from parent-child links is on the left and the full card of the selected task is on the right; a status line is at the bottom. Data refreshes on its own every 10 seconds, so you can keep bdv open while an agent creates, updates and closes tasks.

bdv is careful with your data. The only writes are: adding a comment (`m`), sent as `bd comments add <id> -f <temp file>`; `bd init` in a project without a database; `bd config set issue_id_mode counter` right after that `bd init` if you chose sequential IDs; `bd config set` / `bd config unset` from the settings screen (`s`), each confirmed with `y`; and your group labels, `bd label add|remove <id>… group:<name>`, written after you type the group name and press `Enter` (`t`/`T`) or from `bdv group`. Every other `bd` call runs with `--readonly`, including `bd --readonly dolt start`, which bdv runs when the database server is down (see below). The agent window (`a`) and the queue do not write to bd themselves: they type into your Claude Code sessions, start `claude --bg`, and write only `~/.config/bdv/config.json` (your own keys live there too; while a section is written, `config.json.lock` next to it keeps two bdv from overwriting each other) and their own records of where tasks were sent and how the queue is going, one file per project in `~/.local/state/bdv/projects/`. The project view lives there too (`<dir>-<hash>.view.json`, see "Filters and view"). A task session that bdv starts is asked, in a short rule, to keep its step plan in the task's metadata (`bd update <id> --set-metadata progress_…`, see **Progress** under the agent window): that write is the agent's, made in its own session, and the `progress` item in the agent settings turns the rule off. `bdv skill install` writes only `skills/bdv/SKILL.md` into your Claude Code folders, and only when you run it.

## Features

- **Task tree** from parent-child links: open tasks on top, closed tasks and events hidden until you ask (`c`, `e`), IDs shown without the shared project prefix.
- **Priority groups**: root tasks under `P0`…`P4` headers (`p` toggles); a group card lists its tasks.
- **Tabs**: Tasks, Specs (epics with `███░░░░░ 3/8` progress), Decisions, Memory (`bd memories`) and Templates (`bd formula list` and templates); empty Decisions, Memory and Templates are hidden (Decisions counts with the current filters; a tab whose read failed stays, with the error).
- **Status filter** (`f`) and a **remembered view**: filters and the tab are kept per project.
- **Task card**: markdown description, notes, spec fields (Spec, Design, Acceptance), parent, children, blockers, related tasks and comments; `1`–`9` follow links.
- **Search** that filters as you type, Cyrillic included.
- **Blocked tasks** marked with a red `⊘` and counted in the title of the task list; `R` shows only tasks that are ready to work on.
- **Comments**: write one with `m`, send with `Ctrl+S`.
- **bd settings** screen (`s`): read and change the project's `bd config` with a confirmation for every change.
- **`bd init`** offer in a directory without a database, with hash or sequential IDs.
- **Queue**: a group's tasks or an epic's tickets one by one, each in a new background session; the next starts once bd has closed the previous one.
- **Your own groups** on top of specs: `v` marks tasks, `t` puts them in a group (the bd label `group:<name>`), the group shows in Specs with progress and execution order; `bdv group` does the same from the command line, with `--json` for agents; `bdv list --group …` lists tasks by group, and `bdv skill install` teaches Claude Code agents to use both.
- **Send a task to Claude Code**: `a` lists your Claude Code sessions (every account) and types `/implement <id>` into the one you pick, or starts a new background session with it (`A`). A task that waits for other open tasks (`⊘`) is not sent: bdv shows which tasks to do first instead.
- **Copy** ID, title, description or the whole card as markdown (`y`, `Y`, `D`, `M`).
- **Languages**: English and Russian interface (`BDV_LANG`).
- Mouse: the wheel and clicks, narrow mode for small terminals, light and dark terminal themes.

## Install

bdv reads everything through the `bd` CLI, so install [beads](https://github.com/steveyegge/beads) first and make sure `bd` is in your `PATH`.

### Homebrew (macOS, Linux)

```sh
brew install nizom333/tap/bdv
```

The tap ships bdv as a Homebrew cask with pre-built binaries for macOS and Linux (amd64, arm64). Update with `brew upgrade bdv`.

### Scoop (Windows)

```powershell
scoop bucket add nizom333 https://github.com/nizom333/homebrew-tap
scoop install nizom333/bdv
```

### winget (Windows)

```powershell
winget install nizom333.bdv
```

Submitted to the winget community repository ([microsoft/winget-pkgs#489168](https://github.com/microsoft/winget-pkgs/pull/489168)); available once it is merged. Until then, use Scoop.

### Debian, Ubuntu, Fedora, RHEL, Alpine

Download the package for your system from the [latest release](https://github.com/nizom333/bdv/releases/latest). Asset names (`VERSION` without the leading `v`, for example `0.1.0`):

| Format | amd64 | arm64 |
|---|---|---|
| deb | `bdv_VERSION_amd64.deb` | `bdv_VERSION_arm64.deb` |
| rpm | `bdv-VERSION-1.x86_64.rpm` | `bdv-VERSION-1.aarch64.rpm` |
| apk | `bdv_VERSION_x86_64.apk` | `bdv_VERSION_aarch64.apk` |

```sh
VERSION=0.1.0
curl -LO "https://github.com/nizom333/bdv/releases/download/v${VERSION}/bdv_${VERSION}_amd64.deb"
sudo apt install "./bdv_${VERSION}_amd64.deb"                 # Debian, Ubuntu
# sudo dnf install "./bdv-${VERSION}-1.x86_64.rpm"            # Fedora, RHEL
# sudo apk add --allow-untrusted "./bdv_${VERSION}_x86_64.apk" # Alpine
```

### Arch Linux (AUR)

Coming soon: `bdv-bin` (`yay -S bdv-bin`). Until then, use a release binary or `go install`.

### Go

```sh
go install github.com/nizom333/bdv@latest
```

This puts `bdv` into `$(go env GOPATH)/bin`; `bdv --version` reports the module version.

### Binaries

Every [release](https://github.com/nizom333/bdv/releases) has archives for macOS, Linux and Windows on amd64 and arm64: `bdv_VERSION_OS_ARCH.tar.gz` (`.zip` on Windows), for example `bdv_0.1.0_darwin_arm64.tar.gz`, plus `checksums.txt`:

```sh
sha256sum --ignore-missing -c checksums.txt   # macOS: shasum -a 256 --ignore-missing -c checksums.txt
tar xzf bdv_0.1.0_linux_amd64.tar.gz && sudo mv bdv /usr/local/bin/
```

### From source

You need Go (see `go.mod` for the version).

```sh
git clone https://github.com/nizom333/bdv && cd bdv
make install                     # into ~/.local/bin
make install PREFIX=/usr/local   # somewhere else
```

If `~/.local/bin` is not in your `PATH`, add `export PATH="$HOME/.local/bin:$PATH"` to `~/.zshrc`.

## Usage

```sh
cd <project> && bdv         # .beads is looked up in the current directory and above (up to $HOME)
bdv <id>                    # open on a specific task
bdv --db <path>             # explicit database (same as bd)
bdv --help | --version
```

A typical setup: an AI coding agent such as Claude Code works through the beads tasks in one terminal, and bdv shows the tree in another, so you see what is in progress, what is blocked and what is done without asking.

### Projects without a database

If there is no beads database yet (no `.beads` in the current directory or above, or `bd` reports `no beads database found`), bdv offers to create one instead of exiting: press `i`, check the directory and prefix in the confirmation, then `y` to run plain `bd init` in the current directory with bd's defaults (the prefix is the directory name). The confirmation also shows the ID mode, `IDs: hash (bd default)`; `c` switches it to `IDs: sequential 1, 2, 3` and back. With sequential IDs, a successful `bd init` is followed by `bd config set issue_id_mode counter`; if that command fails, its error is shown and the tree still opens, since the database already exists. Any other key cancels. On success the tree opens, empty. `~/.beads` is bd's global data directory, not a project, so it never counts as a database here. The offer only appears when `--db`, `BEADS_DIR` and `BEADS_DB` are all unset, since otherwise it is unclear where the database should go.

If the Dolt database server is down and bd refuses to start it again (`dolt circuit breaker is open: server appears down`: after a series of failures bd stops trying), bdv starts it itself with `bd --readonly dolt start` (this changes no data: any bd read starts the server the same way while the breaker is closed) and retries for up to 10 seconds while bd's breaker cools down: `starting the server`, then `database server started`. Without the tree (on start) the screen says what happened: when the server stopped and the last error from `.beads/dolt-server.log`, what `bd dolt start` printed, and `d` starts the server again. With the tree open, the same goes into the status line, and `r` tries again. bdv starts the server on its own once per outage: after that only `d` or `r` does, until a load succeeds.

### Settings

`s` opens the project's bd settings, grouped into sections: IDs (prefix, ID mode, hash lengths), statuses and types (custom lists), creating issues (required description, validation, nesting depth) and storage (Dolt auto-commit and auto-push, JSONL export, backups, compaction). Values are read with `bd --readonly config list --json`, `bd --readonly config get <key> --json` and `bd --readonly types --json`; a value you have not set is shown dimmed with `(default)`. `j k` move, the description of the selected setting and its `bd` key are at the bottom, `Esc` goes back to the tree.

`Enter` (or `Space`) changes the selected value: true/false and choices open a list of options under the line (`j k` pick, `Enter` takes it to the `y` confirmation, `Esc` cancels), numbers open an input that checks the range, and the custom status and type lists open an editor where `a` adds a name (`a-z`, `0-9`, `_`), `x` (or `d`) removes the selected one and `Enter` saves the list; built-in statuses and types are shown but cannot be removed. `u` resets a value you have set (`bd config unset`). Every change first shows `<key>: <old> → <new>`, with a warning for risky keys (ID mode, Dolt auto-commit and auto-push, validation `error`, and removing a status or type that tasks still use), and runs only on `y`. The ID prefix is read-only: change it with `bd rename-prefix`. Secrets, `schema_version`, `db`, `actor`, `identity`, `sync.remote` and `federation.*` never appear. A `config.yaml` setting is shown only when `bd config get` reports it as one (`location: config.yaml`); otherwise this bd does not treat it as a file setting and writing it would only leave an unused key in the database, so it is hidden (in bd 0.59 that is `export.auto`). Custom types are read either way. If some values cannot be read, a line says how many, and `r` reads them again. The values shown are the ones bd reports, so `BD_*` environment variables or the global config (`~/.config/bd/config.yaml`) may override what the project file says. Sections have icons, and the description of the selected setting stays in one place at the bottom, so the list does not shift as you move.

### Claude Code sessions

`a` opens a window for the selected task. At the top is the task itself (its status icon, ID and title) and, if bdv has already sent it somewhere, where: `↳ session · busy`. Below are the command (`/implement <id>` by default) and the sessions of **this project**: a single **New session** line and the open sessions whose folder is inside the project. Sessions come from `claude agents --json` of each account: `~/.claude` and every `~/.claude-*` folder with a `sessions/` subfolder (a second account run as `CLAUDE_CONFIG_DIR=~/.claude-x claude`).

A session line has no extra words: the icon shows its state in colour (green `●` free, yellow `◐` busy, grey `○` background), then the name, the account (only when the list has sessions of more than one account), how the command gets there and the task bdv last sent into it (this task is highlighted). The line under the list says the state in words and what `Enter` will do.

- `Herdr`, `tmux`, `iTerm2`: bdv types the command into the session's input and presses Enter. The terminal is found from the session process's environment, so no setup is needed. If the input already has text in it, or it is not visible (a dialog is open), bdv does not type: it copies the command and says why.
- `background`: `Enter` copies the command and opens the session with `claude attach`, `o` just opens it.
- `Desktop`, `Ghostty`, `Terminal`, …: where a session bdv can't type into runs (Claude Desktop and the sessions it spawns, or a terminal without tmux, Herdr or iTerm2): `Enter` copies the command and says where to paste it. Sessions that Claude Desktop started from another session are listed under it, as a tree (`├`, `└`), the way Desktop shows them; bdv reads that link from Desktop's own session files (`~/Library/Application Support/Claude/claude-code-sessions/`), since `claude agents` does not report it.

The list covers the project folder and its subfolders (worktrees, nested packages). `c` copies the command on any line. `o` opens a background session (`claude attach`, `Ctrl+Z` comes back) or a session in a Herdr terminal (`hc attach`, `Ctrl+\` comes back) right in bdv's terminal. The mouse works too: the wheel moves the selection, a click selects a line, a second click on it sends.

`Enter` on **New session** (or `n` on any line) runs `claude --bg -n <id> "<command>"` in the project folder; the account is shown on that line as `← main →`, and `←` `→` switch it. The toast offers `o` to open the new session. `A` does the same at once with the account you used last.

A task that waits for other open tasks (`⊘`: bd `blocks` links, or a parent epic that waits) goes to an agent only after them: `a` and `A` on it open **Do these first** instead of the sessions. It lists the tasks to start with: the blockers, and for a blocker that waits too, its own blockers, down to tasks that wait for nothing, higher priority first; a waiting blocker that is already in progress is listed as well. While an epic waits, its tickets wait too: the epic's ticket queue cannot be started with `a`, and a group queue marks such tickets `⊘` and runs its other ready tasks first; when only waiting ones are left it pauses (`open tasks wait on blockers`), and `Space` resumes it once the epic's blockers are done. `Enter` on a ready one (`▶`) selects it and starts it the way you asked for the first one: `a` opens the sessions window, `A` starts a new session at once. On a task in progress `Enter` (or `o`) opens its session when bdv sent it there and the session is alive (until the session list arrives the window says `looking for sessions…`), otherwise `Enter` takes you to the task. There is no way around it from bdv: if a link is wrong, remove it in bd (`bd dep remove`).

`e` edits the template for this send (`{id}`, `{short}`, `{title}`); `Ctrl+S` while editing saves it as the default.

An epic is a spec (`/to-spec` puts the spec into the epic's description, `/to-tickets` makes the tickets its children), so for an epic the command is `/implement-spec <id>`; it has its own template in the agent settings. bdv does not close the epic: `bd epic close-eligible` closes epics whose tickets are all closed.

**Progress.** A new session that bdv starts for a task (`A`, **New session**, the queue) also gets a short rule through `claude --append-system-prompt`, so the command itself stays `/implement <id>`: before the work the agent splits the task into 3-6 steps and records them with `bd update <id> --set-metadata progress_total=N --set-metadata progress_done=K --set-metadata progress_step="…"`, and after each step it raises `progress_done`. It puts that `bd update` in front of a shell command it runs anyway (`bd update …; <command>`), so it costs no extra turn, and a failed write does not stop the command. bdv shows the share of finished steps: `60%` on the right of the task's line, a `Progress` field in the card (`█████░░░ 3/5 · 60% · tests`) and the current task's percent in the queue window. A task with no plan, or a closed one, shows nothing. An epic does not get the rule (its progress is its tickets), and a send into a session that is already open does not change it. The `progress` item in the agent settings turns the rule off.

After a send or a launch the task card shows a **Session** line: the session name, the account and whether it is free, busy or closed (`claude agents --json` of that account, at most every 10 seconds). bdv remembers where it sent each task in a file per project, `~/.local/state/bdv/projects/<folder>-<hash>.json` (`$XDG_STATE_HOME/bdv/projects/`): not in `.beads`, which is committed to git, and not one shared file, so bdv in different projects never write the same file. It does not change the task; a command you typed by hand is not shown.

`s` in the window opens the agent settings: the default and epic commands, the progress rule (`on`/`off`) and the accounts — `Enter` edits right in the line (on `progress` it switches), `Space` hides or shows an account. They are saved at once to `~/.config/bdv/config.json` (`$XDG_CONFIG_HOME/bdv/config.json`), where `agent.accounts` can also add an account folder by hand (`{"name": "work", "dir": "~/claude-work"}`).

### Your own groups

A group is a set of tasks on top of specs: a release, a sprint, "done by Friday". bdv stores it as the bd label `group:<name>`, so `bd` (`bd list --label group:release-1`), agents and teammates see it too, and a task can be in several groups.

`v` marks a task (`▌` in the first column) and moves to the next one, `Shift+↑`/`Shift+↓` mark a range, `Esc` clears the marks. `t` adds the marked tasks (or the selected one) to a group: the line at the bottom lists existing groups, `Tab` completes the name, `Enter` writes it in one `bd label add` call. `T` removes from a group; if the task is in one group, its name is already filled in. A name is letters, digits and `- _ . /`.

In the Specs tab groups come before epics: `○ # release-1  ███░░░░░ 3/8`. A group's card is like a spec's: progress, a status summary and the tasks in execution order with arrows, `⊘ waits` and `▶ ready`; a task waiting on a blocker outside the group is not ready.

From the command line (for you and for agents; `--json` gives parseable output):

```text
bdv group                          groups: progress and the next task
bdv group show <group|epic>        tasks in execution order
bdv group next <group|epic>        ID of the first task ready to take (exit 1 — none)
bdv group add <group> <id>...      add: ids separated by spaces, commas or --ids a,b; a short id without the prefix works too
bdv group remove <group> <id>...   remove from the group
bdv group delete <group>           dissolve the group
```

All tasks with filters: `bdv list`. By default it shows the tasks that are not closed, sorted by status, priority and date, each with its groups and blockers. Filters combine: `--group a,b` (tasks of these groups), `--no-group` (outside any group), `--epic <id>` (its direct children), `--status s,…`, `--all` (closed ones too), `--ready` (ready to take), `--type`, `-q <text>`. With `--json` every task carries `groups`, `ready`, `waits` and `parent`. Flags and examples live in `bdv list --help` and `bdv group --help`.

To have Claude Code agents call these commands on their own when you ask them to "group these" or "what's left in the release", install the skill: `bdv skill install` writes `skills/bdv/SKILL.md` into every account you have, `bdv skill install --dir .claude` into the project only. The skill is short: it tells the agent when to call bdv, and the agent takes the flags from `--help`.

### Queue

A queue runs a group's tasks or an epic's tickets one by one, each in a new background Claude Code session. `a` on a group in the Specs tab (for an epic, the **Queue of tickets** row in the agent window) opens the queue window: the execution order (`▶` marks the first ready task), the command and the account (`←` `→`). `Enter` starts it.

bdv takes the first ready task and starts `claude --bg` with the queue command. The default is `/implement {id} — when done: code review, commit, then bd close {id}`: the session does the task, reviews and commits, and closes it in bd itself. `e` changes the command for this run, and `Ctrl+S` while editing saves it as the default. The next task starts when bd has closed the previous one and its session is no longer working, so two sessions never edit the repository at once.

The top bar shows progress: `▶ queue # release-1 2/7`, plus `waits for you` when the session needs a permission or an answer. The queue pauses (`⏸`) and says why when:

- the session ended but the task is still open;
- every open task waits on a blocker;
- the session did not start;
- the group or epic is gone.

In the queue window `Space` pauses or resumes, `o` opens the current task's session, and `x` then `y` stops the queue (the session is left alone).

bdv runs the queue, so it has to stay open. The state is kept in `~/.local/state/bdv/projects/<folder>-<hash>.queue.json`: if you close bdv, the next start shows the queue paused with "bdv was closed", and `Space` resumes it. A second bdv on the same project only displays the queue. One queue runs per project at a time.

### Tabs

`[` and `]` switch tabs in a cycle: `Tasks  Specs N  Decisions N  Memory N  Templates N  Sessions N`. The active tab is highlighted. Decisions, Memory and Templates show up only when they have something in them (the open tab stays even if it empties); Sessions is there when `claude` is installed. Each tab remembers its own selection, scroll position and search; the tree's expanded branches and groups stay as they were. `Tab`, card scrolling, copying, comments and `1`–`9` work the same everywhere; `R`, `p` and `e` only act in Tasks, and `c`, `f` and `/` act in Tasks, Specs and Decisions. The status line shows the keys of the current tab.

```text
╭─ ◆ Specs (2) ─────────────────────────╮╭─ demo-app-k3f ──────────────────────────────────────────────╮
│ ◐ k3f Checkout flow       ██░░░░░░ 1/4││ Checkout flow                                               │
│ ○ p7a Product search      ░░░░░░░░ 0/2││  IN PROGRESS   P1 · high  [epic]  ██░░░░░░ 1/4              │
```

- **Tasks** is the tree described above. Subtasks hang off their parent on tree lines (`├──`, `└──` for the last one, `│` under a parent that has more children below); top-level tasks have no lines. The lines leading to the selected task are drawn in the text color, the rest are grey, so you can see where you are in a deep branch.
- **Specs** lists epics, except templates (epics labelled `template`): this is how the to-spec skill publishes a spec, with the spec in the epic's description and its tickets as children. Each line has the status icon, ID, title and progress over the direct children, `███░░░░░ 3/8` (closed of all; event records are not counted). The card shows the whole description, the progress among the chips and a `Tickets` section with every ticket in the order they can be done: a ticket sits under the blocker that finishes last, with an arrow (`├→`, `└→`); its other open blockers are listed on the right (`⊘ waits e.3`), and a ticket that is not started and has nothing open blocking it is marked `▶ ready`. `1`–`9` switch to Tasks and select that ticket. Priority groups do not apply here. Your own groups (`#`, see "Your own groups") come before the epics.
- **Decisions** lists tasks of type `decision` (`bd create -t decision`): why something was done this way. A flat list with the usual card.
- **Memory** shows the notes bd keeps for agents (`bd remember`, `bd memories`): key on the left, text as markdown on the right.
- **Sessions** lists the Claude Code sessions of this project, like the agent window (Desktop's child sessions as a tree), and closed sessions bdv sent tasks to. A line shows the state icon, the name, the task bdv last sent there and where the session runs. The card shows the state, account, folder, session ID, start time, the tasks bdv sent there (`1`–`9` open them) and the command to open the session in another terminal (`cd … && claude --resume <id>`). `o` opens it here (background: `claude attach`, Herdr: `hc attach`) or copies that command, `c` copies it, `x` stops the session after `y` (background: `claude stop` and `claude rm`, in a terminal: SIGTERM to its process — the conversation is kept and `--resume` brings it back; Claude Desktop sessions are stopped in Desktop) or forgets a closed one, `r` reloads.
- **Templates** shows the blueprints bd turns into ready sets of tasks: formulas (`bd formula list`) and templates (epics labelled `template` and bd template molecules, from `bd list --include-templates`). Names on the left, the description on the right. bdv never runs formulas.

Memory and Templates are read with `bd --readonly memories --json`, `bd --readonly formula list --json` and `bd --readonly list --include-templates --flat --json --all -n 0` in the background at startup (that is how bdv knows whether to show the tabs), on `r` in the tab itself and on `r` in Tasks, Specs and Decisions. A failed read is shown in the panel; the other tabs keep working.

### Filters and view

`f` opens the status window: bd's built-in statuses and the project's own statuses (`status.custom` and any status a task has), with checkboxes. `Space` shows or hides the tasks of a status (the tree under the window changes at once), `a` shows all, `Esc` (or the window's own key again, `f` unless you changed it) closes. The `closed` line is the same as `c`. Hidden statuses are listed in the status line (`hiding blocked, deferred`); a task of a hidden status with open children stays in the tree as context, like a closed one with `c`.

```text
╭─ ◆ Statuses ───────────────────────────────────╮
│                                                │
│  [x] ○ open                                    │
│  [ ] ◐ in_progress                             │
│  [x] ● blocked                                 │
│  [x] ❄ deferred                                │
│  [ ] ✓ closed                                  │
│                                                │
│  Space show/hide  a all  Esc close             │
╰────────────────────────────────────────────────╯
```

The view is remembered per project: hidden statuses, `c`, `e`, `p`, `R` and the open tab. Search and the cursor are not kept. The file is `~/.local/state/bdv/projects/<dir>-<hash>.view.json` (`$XDG_STATE_HOME`), next to the dispatch records: one per project, so bdv in different projects never write the same file; it is written through a temp file each time the view changes. A broken file is quietly replaced by the default view. At startup bdv deletes the view files of projects whose folders are gone. `bdv <id>` always opens Tasks. It and the `1`–`9` links show the task even when the filters hide it (closed, an event, a hidden status, not ready) without changing the filters.

## Keys

| Context | Keys |
|---|---|
| Tree | `↑↓`/`j k` move · `→`/`l` expand · `←`/`h` collapse or go to parent · `Enter`/`Space` expand or collapse · `g`/`G` top or bottom |
| Card | `↑↓`/`j k` scroll · `PgUp`/`PgDn` page · `1`–`9` follow link (in any focus; from Specs and Decisions it opens Tasks) |
| Search | `/` open · typing filters at once · `Enter` pin · `Esc` clear |
| Comment | `m` write a comment on the selected task · `Ctrl+S` send · `Esc` close, the draft is kept |
| Agent | `a` send the task to a Claude Code session · `A` new session at once · in the window: `Enter` send · `c` copy · `n` new session · `←` `→` account of the new session · `o` open · `e` command · `s` settings · `r` refresh · `Esc` close |
| Queue | `a` on a group (in Specs) or **Queue of tickets** in an epic's agent window · `Enter` start · `←` `→` account · `e` command · `Space` pause or resume · `o` session · `x` then `y` stop · `Esc` close |
| Groups | `v` mark a task · `Shift+↑↓` mark a range · `t` add to a group · `T` remove from a group · `Tab` complete the name · `Esc` clear the marks |
| Global | `Tab` focus · `[`/`]` tabs · `r` refresh (in Memory and Templates: reload the tab) · `c` closed · `f` statuses · `e` events · `p` priority groups · `R` ready only · `s` bd settings · `?` help · `q`/`Ctrl+C` quit |
| Settings | `s` open · `j k` move · `Enter`/`Space` change · `u` reset to default · `y` confirm · `Tab` bdv settings · `Esc` back to the tree |
| Copy | `y` ID · `Y` title · `D` description (raw markdown) · `M` the card as markdown (title, ID, status, priority, type, description, notes) · `C` the agent command (`/implement <id>`, `/implement-spec <id>` for an epic) |
| Mouse | the wheel moves the selection (or scrolls the list: settings) and scrolls the card · a click selects a task, a second click is `Enter` · `S` turns mouse capture off and on |
| Card hidden, narrow mode | `z` hide or show the card (the tree takes the whole screen; below 80 columns it is always so) · `Enter` open card · `Esc` back to tree |
| No database | `i` offer `bd init` · `c` switch IDs: hash or sequential · `y` run it · `r` retry · `q` quit |
| Database server down | bdv runs `bd dolt start` itself · `d` start it again · `r` retry (with the tree open: start it again) · `q` quit |

The keys work in the Russian layout too: outside text fields bdv reads a Cyrillic letter as the key in the same place (`ь` is `m`, `ф` is `a`), and `,` and `.` (the `?` and `/` keys there) open help and search.

`?` shows the same list inside bdv, and `bdv --help` prints it — both with your own keys.

`C` copies the command the agent window would send for the selected task, using the agent's templates (`/implement <id>`, `/implement-spec <id>` for an epic; the templates are set with `s` in the agent window), so you can paste it into any Claude Code session.

### bdv settings: interface and keys

The settings screen (`s`) has two tabs at the top: **bd · project …** (this project's bd settings) and **bdv · all projects**; `Tab` switches between them. bdv settings have two sections. **Interface**: the language (system, English, Русский — it switches at once) where the task card goes (right of the list or below it; in a narrow window there is still one pane), what the mouse wheel does over the list (moves the selection, the default, or scrolls the list and leaves the selection alone) and the colors: Terminal (the default: the terminal's own 256-color palette, light or dark to match its background), Nord, Gruvbox, Solarized or Dracula — each with a sample in the list, applied at once. `Enter` opens the list of choices under the line, `j k` pick, `Enter` sets it, `u` puts the default back. **Keys**: the actions of the main screen — copying, the `c` `f` `e` `p` `R` filters, tabs, search, refresh, comment, agent, groups, mouse and the card. `Enter` on a line waits for the new key and saves it at once; `u` puts the default back. A key that is taken is refused with the action that holds it (`y is taken: copy ID`). Navigation (arrows, `j k h l g G`, PgUp/PgDn), `Enter`, `Space`, `Esc`, `Tab`, `1`–`9`, `Shift+↑↓`, `Ctrl+C`, `?` `s` `q`, and `x` (stops a session in the Sessions tab) never change, `c` can be given only to "closed tasks" (in the Sessions tab it copies the session command), so help, settings and quit are always where they were; keys inside windows (agent, queue, statuses, settings) stay as they are too. Once an action has a new key, its old key does nothing. Help, the status-line hints and empty-panel hints show your keys. The keys are the same for all projects and live in `~/.config/bdv/config.json`, only the differences from the defaults:

```json
{ "keys": { "copy_command": "K", "toggle_closed": "H" } }
```

An unknown action, or a key that is taken or not allowed, is skipped and named in the status line at startup.

The mouse wheel acts on the pane under the cursor: over the list it moves the selection and the card follows, over the card it scrolls the card. With "Mouse wheel: scrolls the list" in the bdv settings the wheel scrolls the list instead and leaves the selection and the card alone; the next key brings the list back to the selection. A click on a task selects it and opens its card; a second click on the selected task works like `Enter` (expands or collapses it; in a narrow window opens the card). Clicks outside the list do nothing.

A task is waiting (blocked) when it is not closed itself and has a `blocks` dependency on a task that is not closed; a blocker missing from `bd list` counts as open. A task inside a waiting epic (or under any waiting parent) waits too, as in `bd ready` and `bd blocked`: it gets `⊘`, its card says `⊘ waits together with X: it waits for other tasks` (X is the ancestor whose own blockers hold it), in a spec's tickets, `bdv group show` and `bdv list` it shows `⊘ waits X` (the same X), and in the queue window it gets `⊘`. A closed task never waits, whatever its blockers. Waiting tasks get a red `⊘` before the title in the tree, the title of the task list adds `⊘ N waiting` (tasks visible under the `c`/`e` toggles), and the card says `⊘ waiting on N open blockers` under the card fields. `R` keeps only tasks that are ready to work on (not blocked); parents of ready tasks stay as dimmed context. It combines with search, groups and `c`/`e`, and the status line shows `ready`. Blocked tasks are not nested under their blockers in the list: the card's `Blocked by`/`Blocks` sections show the links. `Blocks` is a tree of every task that waits for this one, directly or down the chain, in the order they can be done (like a spec's tickets): each task under the blocker from the tree that finishes last, the tasks only it holds at the top, with `⊘ waits X` for what else it waits for. Priorities do not travel along `blocks`: a P1 task can block P3 tasks, and each stays in its own priority group.

Priority is bd's number 0–4, where 0 is the most urgent: P0 critical, P1 high, P2 medium (the bd default), P3 low, P4 backlog. "Priority" in the bdv settings (`s` → `Tab`) picks how it is shown: code and word (the default: `P1` in list rows, `P1 · high` in group headers and the card's Priority field), words (`high`; list rows use short ones of one width: `crit`, `high`, `med`, `low`, `later`), bars like a signal meter (`▮▮▮▯`, P0 is full) or code only (`P1`, as before). Copying the card (`M`), `bdv list` and `bdv group` always write `P1`: agents and bd read them.

The card shows the title, then its fields with captions in two columns (status and priority, type and assignee, labels, created and updated, closed; one column in a narrow card), then the sections that have content: `Description`, `Notes`, and the spec fields from `bd show` — `Spec` (the `--spec-id` path or link), `Design` and `Acceptance` (markdown) — followed by `Parent`, `Children`, `Blocked by`, `Blocks`, `Related` and `Comments`. Section names stay in English in every language. A line of the description or notes written as `a. | b. | c.` (agents often write notes that way) is shown as a bulleted list; markdown tables stay tables.

Priority groups (`p`) collect root tasks under `P0`…`P4` headers. With a header selected, the card shows how many tasks the group has, a status summary and a `Tasks` section listing them in tree order as `[n] icon id  title` (a red `⊘` marks waiting ones); the list follows `c`, `e`, `R` and search, and `1`–`9` jump to the first nine.

Copying puts the text on the clipboard as `bd` stores it, markdown included; only control characters are removed. A small box with a green border appears in the top right corner for 3 seconds and says what was copied (`✓ copied ID: …`, `copied title`, `copied description`, `copied card`); it takes no keys. The other copies (the command from the agent window, a session's command in Sessions) show the same box. `nothing to copy` (the description is empty or a group header is selected) and a copy error (in red) stay in the status line.

To select text with the mouse while bdv captures it, hold Shift and drag (Ghostty, iTerm2) or Fn and drag (Terminal.app). Or press `S` to turn mouse capture off: the terminal's normal selection works, the wheel no longer scrolls the panes, and the status line shows `mouse off` until you press `S` again. While capture is off bdv also turns off the terminal's alternate scroll mode (DECSET 1007), so the wheel is not turned into arrow keys that would move the cursor; it is turned back on by the next `S` and on exit.

## Configuration and language

bdv has no config file of its own. It finds the database the way `bd` does: `--db <path>`, then `BEADS_DIR` / `BEADS_DB`, then `.beads` in the current directory and above. Project settings live in bd and are edited from the settings screen (`s`).

The interface is in English by default. It switches to Russian when the locale starts with `ru`: the first non-empty of `LC_ALL`, `LC_MESSAGES`, `LANG`. The language chosen in the bdv settings (`ui.lang` in `~/.config/bdv/config.json`) is used instead of the locale; `BDV_LANG=en` or `BDV_LANG=ru` overrides both.

```sh
BDV_LANG=ru bdv
```

## Why not bv?

[beads_viewer](https://github.com/Dicklesworthstone/beads_viewer) (`bv`) is a great, feature-rich viewer for beads, with graph analytics and more views than bdv will ever have. If you want those, use bv. bdv aims at something smaller: one screen, a tree and a card, a fast start, and a strictly read-only view of your `bd` data apart from the few confirmed writes listed above. It is meant to sit in a split next to your agent and stay out of the way. The two work fine side by side.

## Contributing

Bug reports, ideas and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for how to build, test and send changes.

## License

[MIT](LICENSE)
