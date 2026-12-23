---
sidebar_position: 22
---

# profile

Save named selections of skills, [MCP servers, hooks and plugins](#kinds), and switch what is deployed to your tools. Installed source skills stay available for editing, updating and auditing. This command is separate from the security policy selected by `audit --profile`.

## Usage {#usage}

```bash
skillshare profile                          # Same as list
skillshare profile list --json
skillshare profile show frontend --json
skillshare profile create frontend --description 'UI work' --add-include 'frontend__*'
skillshare profile edit frontend --add-include design-review --add-exclude 'frontend__legacy-*'
skillshare profile rename frontend web
skillshare profile delete web                # Only while inactive here
skillshare profile use frontend --dry-run
skillshare profile use frontend
skillshare profile use --none
```

All commands accept `-g` / `--global` and `-p` / `--project`, with normal project auto-detection. `use` without a name opens a terminal picker; scripts must supply a name or `--none`.

## Definition options {#definition-options}

| Flag | Meaning |
|------|---------|
| `--description T` | One-line description for create/edit |
| `--add-include P`, `--remove-include P` | Add or remove an exact include pattern; repeatable |
| `--add-exclude P`, `--remove-exclude P` | Add or remove an exact exclude pattern; repeatable |
| `--json` | Structured output for reads, definition changes and switches |

Names use 1–64 lowercase letters, digits, underscores or hyphens, starting with a letter or digit. `none` is reserved. Patterns use Go `filepath.Match` on the **flat source name**, such as `frontend__button`, regardless of the target's naming mode. Quote globs so your shell does not expand them.

Create without patterns makes an empty selection. The rest of this paragraph covers profiles without [`extends`](#extends). A definition with no `skills` key does not limit skills; `skills: {}`, empty includes and blank-only includes select nothing. Excludes require an include key: use `include: ['*']` for everything except the exclusions. Explicit `include: []` with excludes is valid; show marks those excludes as inert.

Unknown keys are preserved on save, but make that definition, and any that extend it, unusable on this version.

Definition changes save without syncing. Changes affecting the active selection, including edits to a profile it extends, print `Next: skillshare sync`. Renaming the locally active definition follows its name in local state. Deleting it is refused until you switch away.

## Extend other profiles {#extends}

`extends` lists profiles from the same config to build on. Set it in the config file; no flag edits it.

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

These rules apply to `skills`, `mcp`, `hooks` and `plugins` separately; the text uses skills.

- **Combining:** a profile starts with every skill any of its bases selects, adds its own `include`, then drops its own `exclude`. Bases can extend other profiles.
- **Adding back:** a base's `exclude` narrows only that base. Above, `server` includes `git__release` again.
- **Silent base:** A base is silent for a kind if neither it nor its own bases mention that kind. For example, a base that lists only MCP servers adds no skills. If every base is silent about skills, the profile's own `include` is the whole selection; without an `include` key, it starts from all skills. `profile create` writes `skills: {}` when given no patterns. This makes the base non-silent for skills. It selects nothing without `extends`, selects all skills if it extends only silent bases, and otherwise inherits the selection from its non-silent bases.
- If another profile extends a base that is silent about skills, give the base a `skills` list before removing skills from it or the removal will be refused.
- **Exclude alone:** with at least one base, `exclude` needs no `include` key.
- **Broken base:** a missing or unusable base, or a cycle, makes the profile unusable, with a reason such as `base profile "base" does not exist`. If that profile is active, sync [refuses until repaired](#state-and-recovery).
- **Rename and delete:** renaming a base updates every `extends` that lists it. Deleting one is refused if a profile that extends it is usable or contains keys this version does not recognize: `cannot delete profile "base": extended by laptop, server`.

`profile show` prints `Extends: base` and marks inherited skills, such as `git__commit (from base)`. The name is the profile whose `include` matched, which can be a base's own base. If several bases select a skill, the first one listed is used. A skill the profile includes itself has no mark.

## MCP servers, hooks and plugins {#kinds}

`mcp`, `hooks` and `plugins` take `include` and `exclude` like `skills`. Set them in the config file; the pattern flags edit only `skills`. Patterns match server names, `hooks.entries` names and plugin package names.

- **Not mentioned:** a kind that neither the profile nor its bases mention is not restricted. An empty `include` without `extends` selects none of that kind; `--allow-empty` covers skills only, so there is no confirmation.
- **Only narrows:** a profile never turns on a disabled hook or plugin, or gives a server new targets.
- **Projects:** entries under `mcp.projects` and `hooks.projects` stay, including shared `global: false` servers. So do a project config's `disabled: true` servers. A [Pi exposure override](/docs/reference/commands/mcp#override-a-global-server) goes with the global server it changes.
- **Applying:** `skillshare sync --all` applies MCP servers and hooks, and `sync --all --plugins` plugins too; `sync mcp`, `sync hooks` and `sync plugins` apply one kind. `profile use` prints the command to run when the old or new profile restricts one of these kinds.
- **Removing:** sync removes the servers and hooks Skillshare wrote. One edited since is kept and reported as a conflict, which blocks that sync; `sync --all` then changes nothing. `skillshare sync mcp --replace-entry TARGET:SERVER` removes the edited server after a backup. `skillshare hooks sync NAME --replace` leaves an edited Agent hook in place and stops managing it; for Git hooks it rewrites the whole Skillshare hooks file after a backup.
- **Plugins:** a left-out plugin is uninstalled at the next plugin sync, as after `plugin disable`. Its package stays in the shared config. `plugin check` makes no native changes for it, and `plugin update` doesn't install or update it; if its shared source changed, `update` may uninstall the old installation, as the next sync would. An explicit `plugin update NAME --source-ref REF` still records the new ref in the shared config.
- **Imported plugins:** for Cursor, Antigravity, Copilot, Antigravity CLI, Grok, Muse and OMP, Skillshare cannot reinstall a plugin whose binding has no `source`. It stays installed even when the profile leaves it out.

Agents and extras are not part of a profile.

`profile show` lists each restricted kind with its count, names, origins and unmatched includes, plus the plugins that cannot be left out, such as `legacy/cursor has no source and cannot be left out`. Unrestricted kinds are not listed.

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

## Switch options {#switch-options}

| Flag | Meaning |
|------|---------|
| `--dry-run`, `-n` | Plan without changing retained files or creating a lock |
| `--no-sync` | Record the selection as pending; run `skillshare sync` later |
| `--none` | Clear the active profile and restore the normal target selection |
| `--allow-empty` | Confirm zero selected skills when enabled source skills exist |
| `--discard-edits` | Snapshot and verify the listed modified managed copies before discarding them |

A switch visits this config's valid, enabled merge/copy skill targets only. Target filters and skill routing still apply. It does not sync agents, extras, plugins, MCP settings, hooks, registered `projects:` targets or symlink-mode targets; [MCP servers, hooks and plugins](#kinds) need their own sync. A missing symlink target root is not created. Symlink targets need merge/copy mode for profiles to affect their contents.

Edited managed copies and unmanaged entries are kept across copy/merge mode changes. A switch that would replace or prune one refuses and lists its reason. Use `skillshare collect` to retain authored changes in the source. `--discard-edits` only authorizes the listed modified managed copies; it never authorizes unmanaged content. The snapshot must contain the planned bytes, and the writer checks again before deletion. Edits made after planning remain in place.

Snapshots use the existing global backup directory, or `.skillshare/backups` in project mode. Text and JSON output include their paths and restore commands. Existing backup retention applies: restore before cleanup removes the snapshot. The same snapshot rule applies to ordinary `sync --discard-edits`, independently of JSON output. `--no-sync` cannot be combined with discard.

## State and recovery {#state-and-recovery}

Definitions live under `profiles:` in the global or project config. Active selection is machine-local, keyed by the canonical config path under `ProjectStateDir()/profiles`. `SKILLSHARE_CONFIG` selects a separate identity; symlink aliases of the same config share it. Moving a config or using another checkout gives it a new local selection. On Windows the state directory stays outside a shared config git root.

A completed switch exits zero and clears pending, which tracks skills only. A refused switch exits nonzero without changing state or targets. A partially applied switch exits nonzero, leaves the new active name with `pending: true`, and reports each target. Retry `skillshare sync` or the same `profile use`. A pending clear-to-none retry keeps edit protection until every eligible target completes. An ordinary sync warns about kept entries while continuing its other work.

Mutations and skill sync take a bounded file lock before reloading config/state. The empty lock file is retained after release, including after non-dry refusals, so waiters always lock the same file. Dry runs and reads create no lock or directories. Legacy copy verification may use private temporary replay scratch, removed before returning.

Missing, unusable or unreadable active state blocks skill, MCP, hook and plugin sync, diff, analyze, the sync matrix and target-bound skill serving. When the active profile is unusable, `skillshare mcp check` and non-interactive `skillshare mcp list` fail with the profile error. Status and profile list show the cause. Repair with `skillshare profile use <name>` or `skillshare profile use --none`; neither silently falls back to all skills. Filesystem permission problems may need repair first.

With no profile key or state, existing commands retain their behavior. Inactive definitions are inert, apart from locking ordinary skill sync. Older binaries ignore local selection and can drop definitions when saving config. Copy manifests now record output fingerprints; only bytes and relative paths count, excluding the standard ignored files. Modes, ownership and timestamps are not preserved edits.

## JSON {#json}

Switch output contains `profile: {previous, active, pending}`, `complete`, per-target `targets` with `added`, `refreshed`, `removed`, `converted`, `kept_modified`, plus `blocked`, `symlink_targets` and `snapshot`. Target state is `applied`, `incomplete` or `failed`. Check the exit code as well as the result. List/show include definition usability, selected names, unmatched patterns and, for show, per-target selected counts. Each row also has `extends`, a list, and `origins`, which maps each inherited skill to the profile it came from. Show adds `kinds` when a profile restricts MCP servers, hooks or plugins: per kind `selected`, `origins`, `unmatched`, and `retained` for plugins that cannot be left out or `error` when that part of the config cannot be read.

See [configuration](/docs/reference/targets/configuration#profiles), [filtering](/docs/reference/filtering#profiles), [sync](/docs/reference/commands/sync) and [status](/docs/reference/commands/status).
