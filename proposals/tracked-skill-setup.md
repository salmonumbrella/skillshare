# Feature Proposal: Keep agents and hooks with a tracked skill

Related issue: [runkids/skillshare#1391](https://github.com/runkids/skillshare/issues/1391)

## Problem

I updated a skill on two machines. Both got the new scripts. Both kept a
30-second timeout where the skill now needed 60 seconds. One host loaded
another host’s Markdown agents, and adding a TOML agent needed another file
mapping. Everything looked up to date.

Directory extras and managed hooks solve this once someone translates the
setup into local config. That translation goes stale independently of the
checkout. Sharing the config just shares the stale settings.

## Proposed Solution

Offer one opt-in during a tracked skill install. For example, given this
synthetic repository:

```text
SKILL.md
agents/claude/editor.md
agents/codex/editor.toml
agents/opencode/editor.md
hooks/hooks.json
hooks/check.js
```

```sh
skillshare install example/editor --track --with-setup --dry-run
skillshare install example/editor --track --with-setup
```

Show the agent files, destinations and each hook’s event, matcher, timeout,
command and target before writing anything. Let the user select components.
In unattended use, require an explicit reviewed selection. Leave plain
`--track` alone. Never execute repository code during discovery.

- Match immediate host directories to configured targets by agent identity.
  Use directory extras with original filenames and a host-specific extension
  filter. Resolve the destination from the local account. Skip unknown hosts,
  unsupported formats and missing destinations with a reason.
- Read native command hooks from `hooks/hooks.json` for Claude Code and Codex.
  Start with a narrow form such as `node "${CLAUDE_PLUGIN_ROOT}/hooks/check.js"`.
  Parse it as data, validate the relative path, and construct a safely quoted
  command against a reviewed snapshot. Preserve sibling resources. Skip
  unsupported commands, events and plugin overrides explicitly. Never infer
  commands from prose or script names.
- Save selections by tracked source and target in local install metadata.
  Reuse the extras and hook managers for conflicts, ownership and removal.
  Refuse collisions with existing registrations, including an enabled native
  plugin for the same source. Offer a preview for migration from hand-written
  settings. Never grant host trust.

### Updates and removal

Only `update` fetches changes. After its usual audit, it records the candidate
revision. The next `sync` reconciles selected directories from that revision
without fetching. A failed audit leaves the current selection unchanged.
Show added and removed files and preserve local edits. A new host
needs a selection. Stage executable changes separately. A new checkout must
not change what an approved command runs through a live link. Keep the last
reviewed snapshot active until the user accepts the new revision. Compare
the full snapshot, including imported files, even when the command text
stays the same. Reject symlink escapes and path traversal before staging.
Expose the active and pending revisions to `status`, `check`, `doctor`, sync
output and the dashboard through one shared record. Report a missing snapshot
as an error. Clients without review controls must leave pending changes alone.

On uninstall, detach only owned entries. Preserve modified files and keep
snapshots referenced by retained hooks. A failed update must leave the
previous working setup recoverable.

### Acceptance checks

1. Install the fixture into two isolated homes with different paths. Each
   host gets only its files. A second sync changes nothing.
2. Add a TOML agent and change a timeout. Sync picks up the agent and
   previews the hook change. Decline on one machine and approve on the other.
   Verify the old command still runs the old code on the first machine.
3. Change only a script dependency, then try a symlink outside the checkout.
   The first update needs review. The second fails before writing.
4. Test a duplicate plugin, an unrelated local hook and a modified agent.
   Neither sync nor uninstall overwrites user work or runs a hook twice.
5. Reject setup for project, linked and untracked installs. Leave existing
   installs without setup metadata unchanged. Refuse ambiguous targets and
   honor frozen revisions. A prior audit exception cannot approve a hook.
   Verify all status views agree before and after review and removal.

## Alternatives Considered

Native plugin installation works for hosts that support the full package.
Unpacking currently skips agents and hooks. A new manifest would duplicate
host metadata. Start with the directories and hook file publishers already
ship. Repositories with only README instructions still need manual setup.

## Scope

- [ ] Small (1-3 files, < 200 lines)
- [ ] Medium (3-10 files, 200-500 lines)
- [x] Large (10+ files, 500+ lines)

CLI first. Install, tracking, audit, extras, hooks, sync and uninstall share
the ownership record. Include read-only dashboard status. No new runtime dependency.

## Open Questions

Should the first release offer agent directories alone while the hook
snapshot and approval flow are reviewed? I’d keep both in the proposal
and start with global installs.
