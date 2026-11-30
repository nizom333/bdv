---
name: bdv
description: Task groups and filtered task lists over beads (bd) via the bdv CLI. Use when the user asks to group tasks, list or filter tasks by group, epic or readiness, pick the next task of a group or epic, or mentions bdv or a `group:<name>` label.
---

# bdv

bdv sits on top of bd in any project with a `.beads` folder. bd stays the tool for creating, editing and closing tasks; bdv adds **groups** and **filtered lists**.

`bdv --help`, `bdv list --help` and `bdv group --help` are the source of truth for flags. Read the relevant one before the first call in a session.

## Commands

- `bdv list [filters] --json`: every task with `groups`, `ready`, `waits` (open blockers, `[]` when none) and `parent`. Filters by group, epic, status, readiness and type: see `bdv list --help`.
- `bdv group --json`: the groups, their progress and task IDs.
- `bdv group show <group|epic> --json`: tasks in execution order.
- `bdv group next <group|epic>`: prints the ID of the next task to take. Exit code 1: nothing is ready; 2: no such group or epic.
- `bdv group add <group> <id>...`, `bdv group remove <group> <id>...`, `bdv group delete <group>`: change membership.

## Rules

- Pass `--json` whenever you parse the output.
- A group is the bd label `group:<name>`. One task can sit in several groups.
- Group names use letters, digits and `- _ . /`, and must not start with `-`.
- IDs may be short: `12` resolves to `<prefix>-12` when it is unique.
- Change groups through `bdv group`, so the name check and short IDs apply.
- To work through a group, run `bdv group next <group>`, do that task, close it with `bd close <id>`, then ask for `next` again.
- Never start a task whose `waits` is not empty: its blockers come first. Take a blocker that is `ready` (or its own blocker, down the chain), finish and close it, then come back. `bdv group next` already returns only ready tasks.
- The task queue (one task per new session) runs only inside the bdv TUI. Point the user at the `a` key on the group in the Specs tab.
