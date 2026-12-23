# Profiles

Profiles select deployed skills without uninstalling source skills, and optionally MCP servers, hooks and plugins. Agents and extras are not part of a profile. They are separate from `audit --profile` security policies.

```bash
skillshare profile list --json
skillshare profile create writing --add-include 'docs__*'
skillshare profile show writing --json
skillshare profile use writing --dry-run --json
skillshare profile use writing
skillshare profile use --none
```

Use `-g` or `-p` to choose a config. Definitions are shared YAML under `profiles`; active state and pending are local to the canonical config identity. No `skills` key is unrestricted; `skills: {}` or empty/blank includes select nothing. Match flat source names with Go globs. Excludes require an include key; `include: ['*']` means everything before exclusions. New profiles without patterns are empty.

## Extending profiles

`extends` changes the rules above. Set it in the config YAML; no flag edits it:

```yaml
profiles:
  base:
    skills: {include: ['git__*', 'docs__*'], exclude: [git__release]}
    mcp: {include: [docs-search]}
    hooks: {include: [format]}
    plugins: {include: [review]}
  laptop:
    extends: [base]
    skills: {include: ['frontend__*']}
    mcp: {include: [browser]}
  server:
    extends: [base]
    skills: {include: [deploy, git__release], exclude: ['docs__*']}
    mcp: {include: [sentry]}
```

Rules apply to `skills`, `mcp`, `hooks` and `plugins` separately:

- Start with every skill any base selects, add own `include`, then drop own `exclude`. A base's exclude narrows only that base, so a child can include the skill again.
- A base is silent for a kind if neither it nor its own bases mention that kind. For example, a base that lists only MCP servers adds no skills. If all bases are silent about skills, own `include` is the whole selection; with no `include` key, start from all skills. An explicit `skills: {}` makes a base non-silent for skills. It selects nothing without `extends`, selects all skills if it extends only silent bases, and otherwise inherits the selection from its non-silent bases.
- If another profile extends a base that is silent about skills, give the base a `skills` list before removing skills from it or the removal will be refused.
- `exclude` needs no `include` key.
- A missing, unusable or cyclic base makes the child unusable; `profile show` gives the reason. Fix the YAML, or switch away if it is active.
- Rename updates every `extends`. Delete refuses and lists dependent profiles that are usable or contain keys this version does not recognize.
- `profile show` prints `skill (from base)` for inherited skills; JSON rows have `extends` and `origins`.

## MCP servers, hooks and plugins

`mcp`, `hooks` and `plugins` take `include`/`exclude` like `skills`, matching server, `hooks.entries` and plugin package names. Edit the YAML; pattern flags change only `skills`.

- A kind neither the profile nor its bases mention is unrestricted. Profiles only narrow: they never enable a disabled hook or plugin or add targets. `mcp.projects` and `hooks.projects` entries stay.
- Apply with `skillshare sync --all` (MCP, hooks) or `skillshare sync --all --plugins`; `profile use` alone switches only skills.
- Sync removes what Skillshare wrote. An edited server or hook is kept as a conflict that blocks the sync. After the user agrees, `sync mcp --replace-entry TARGET:SERVER` removes the server; `hooks sync NAME --replace` leaves an Agent hook in place and stops managing it, but rewrites the Git hooks file.
- A left-out plugin is uninstalled at the next plugin sync and its package stays in the config. Preview with `sync plugins --dry-run --json`. Cursor, Antigravity, Copilot, Antigravity CLI, Grok, Muse and OMP bindings without a `source` stay installed and cannot be left out.
- `profile show` lists each restricted kind; JSON has `kinds` with `selected`, `origins`, `unmatched`, `retained`, `error`.

`skillshare profile show server` shows skill counts by target before the restricted kinds.

```text
  Profile   server (3 of 4 skills)
✓ server    3 skills (active)
  Extends: base
  Include: [deploy git__release]; exclude: [docs__*]
  deploy
  git__commit (from base)
  git__release
  claude: 3 selected
  MCP servers: 2 selected
    docs-search (from base)
    sentry
  Hooks: 1 selected
    format (from base)
  Plugins: 1 selected
    review (from base)
```

## Editing and switching

`edit` accepts `--description`, `--add-include`, `--remove-include`, `--add-exclude`, `--remove-exclude`; pattern flags repeat. `rename` follows the locally active name; `delete` refuses an active definition. Definition changes affecting active selection require a later sync.

`use` accepts `--dry-run`, `--no-sync`, `--none`, `--allow-empty`, `--discard-edits`, `--json`. It syncs valid enabled merge/copy skill targets, excluding registered projects and every other resource kind. Profiles narrow target filters and metadata routing. Symlink-mode roots remain unchanged.

A refused switch changes no state or target. An incomplete switch leaves the new active name pending and exits nonzero; retry `skillshare sync`. Modified managed copies and unmanaged collisions are kept. `--discard-edits` snapshots and verifies each listed modified copy and rechecks before deletion; it cannot discard unmanaged content. Ordinary `sync --discard-edits` uses the same rule while a profile or pending switch exists. Text and JSON report snapshot paths, retention and restore commands. Collect authored changes when they should become source content.

Reads/dry runs create no lock. Non-dry operations retain an empty local lock file and its directories even on refusal; never delete it to bypass a running command. Unavailable active state refuses skill operations and MCP, hook and plugin sync. When the active profile is unusable, `mcp check` and non-interactive `mcp list` fail with the profile error. Repair with `profile use <name>` or `profile use --none`. Older binaries ignore the local selection and may drop definitions when saving. No-profile behavior stays unchanged except copy output fingerprint bookkeeping.

## Dashboard workflow

Start `skillshare ui -g`, or `skillshare ui -p` from the intended project.
The Library's Profiles page creates, edits, renames and deletes definitions.
Pattern edits use a server preview of selected flat names and unmatched patterns;
without `extends`, an empty include is intentional, and an omitted skills section
stays unrestricted until the user chooses specific skills. Failed saves retain the draft for retry.

List, card and tree skill selections offer Add to profile / Remove from profile.
Folders expand to exact source flat names and overlapping selections deduplicate.
Glob-blocked additions refuse atomically; agents have no membership action.
Definition changes never activate or automatically sync. Active edits offer an
explicit skills preview and apply action; inactive deletion requires confirmation,
and active deletion is refused even if it became active after the page loaded.

The header picker previews switches and requires separate consent for an empty
selection and snapshot-first discard. Preserve returned restore commands and
retention details. Repair incomplete targets, then explicitly sync from the pending
banner, including when the preview shows no changes. Missing active definitions
require choosing a usable profile or All skills; no silent fallback occurs.
