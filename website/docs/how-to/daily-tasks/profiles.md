---
sidebar_position: 4
---

# Work with profiles

Profiles save named selections of installed skills, and optionally of
[MCP servers, hooks and plugins](#kinds). Switching changes what reaches this
configuration's tools; it keeps source skills available for editing, updating and
auditing. Agents and extras are the same under every profile. Profiles are separate
from security policies used by `audit --profile`.

## Choose the scope {#scope}

Open the dashboard for the configuration you want to change:

```bash
skillshare ui -g
# Or, from a project root:
skillshare ui -p
```

Global and project definitions are independent. Definitions live in shared config
YAML, while the active name and pending state are local to this configuration.
Another checkout can select a different profile from the same definitions.

## Create a selection {#create}

1. Open **Profiles** in the Library navigation, after Skills.
2. Choose **Create profile**, enter a name and a one-line description.
3. Add include patterns and optional exclude patterns. Press Enter or leave the
   pattern field to commit a pattern, then review **Selected skills**.
4. Choose **Create profile**. Creating a definition does not activate or sync it.

Names contain lowercase letters, digits, underscores or hyphens, starting with a
letter or digit, up to 64 characters. `none` is reserved. Patterns match flat
source names, such as `frontend__button`, with Go globs. Use `frontend__*` for a
group or `*` for all skills before exclusions. The preview comes from the server;
it lists selected names and warns about include patterns matching nothing.

These rules are for a profile that doesn't [extend another](#extend). An empty
include selects **no skills**. A definition without a `skills` section
passes all skills through; editing only its description preserves that behavior.
Choose **Select specific skills** to deliberately restrict it. Excludes retained
with an empty include are inert until an include is added again.

## Build on another profile {#extend}

When machines share most of their setup, put the shared part in one profile and
list it under `extends` in the others. Edit the config file to add it; there is no
command flag for it:

```yaml
profiles:
  base:
    skills:
      include: ['git__*', 'docs__*']
      exclude: [git__release]
    mcp:
      include: [docs-search]
    hooks:
      include: [format]
    plugins:
      include: [review]
  laptop:
    extends: [base]
    skills:
      include: ['frontend__*']
    mcp:
      include: [browser]
  server:
    extends: [base]
    skills:
      include: [deploy, git__release]
      exclude: ['docs__*']
    mcp:
      include: [sentry]
```

`laptop` gets everything `base` selects plus the frontend skills and the `browser`
MCP server. `server` adds `deploy` and the `sentry` MCP server, adds back the
`git__release` that `base` leaves out, and drops the docs skills. Both get only the
`format` hook and the `review` plugin. On the server, run:

```bash
skillshare profile use server
skillshare sync --all --plugins
```

`profile use` switches the skills; the sync applies the rest. A later change to `base`
reaches each machine once it has the updated config and runs the same sync.

`skillshare profile show server` marks each name that came from a base:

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

See [the full rules](/docs/reference/commands/profile#extends) for several bases,
bases without a `skills` section and broken bases.

## Select MCP servers, hooks and plugins {#kinds}

Add `mcp`, `hooks` or `plugins` to a profile in the config file, as above. Each lists
names from this config and accepts the same patterns as `skills`. A kind that neither
the profile nor its bases mention is not restricted.

A profile only narrows what the config already delivers. It doesn't turn on a disabled
hook or plugin or give a server new targets, and entries under `mcp.projects` and
`hooks.projects` keep syncing.

After a switch, `skillshare sync --all` adds and removes MCP servers and hooks. Add
`--plugins` for plugins: one the profile leaves out is uninstalled at that sync, stays
in the config, and is installed again when a profile selects it.

Sync removes only what Skillshare wrote. If you edited a server or hook that the
profile leaves out, sync keeps it and stops with a conflict until you settle it. See
[the full rules](/docs/reference/commands/profile#kinds), including the imported
plugins a profile can't leave out.

## Assign from Skills {#assign}

Select skills in list or card view, or select a folder and its skills in tree
view. Choose **Add to profile…** or **Remove from profile…**, then choose a usable
profile. Folder selections expand to source skill names; overlapping selections
send each skill once. These actions are unavailable for agents.

Assignment changes only the definition. It does not activate a profile, sync,
remove source files, or override ignore rules, target filters or skill routing.
Adding removes an exact exclusion when possible. A matching glob exclusion
refuses the whole batch and names the skill and pattern. Your selection remains
available to retry after resolving the error. Unusable profiles show their reason
and cannot be chosen.

## Edit, rename and delete {#edit}

Open a usable profile from **Profiles**. Edit its description or patterns and
review the live selected list. **Save profile** is enabled only for changes;
**Cancel** resets the draft to the last saved form. A failed save keeps your draft
for retry. Saving the active definition offers **Sync now**: open the skills
preview, inspect it, then explicitly choose **Sync Now** to apply.

**Rename profile** changes its name without replacing its patterns or activating
an inactive profile. Save or cancel a dirty draft before renaming. Renaming the
locally active definition follows that name in local state. Profiles that extend it
are updated to the new name.

**Delete profile** requires confirmation and is disabled for the active profile.
Switch away first. A profile that others extend cannot be deleted either; the error
names them. Remove it from their `extends` first. If it becomes active elsewhere before your request arrives,
the server refuses deletion. Deleting an inactive definition leaves installed
source skills and target files in place. Definitions with unsupported fields are
shown with a reason instead of opening an editor that might overwrite them.

## Switch and recover {#switch}

Use the profile picker in the dashboard header to preview a switch. Target filters
still apply after the profile selection. Only this scope's enabled merge/copy
skill targets participate; symlink targets and other resource kinds stay separate.
MCP servers, hooks and plugins change at the [next sync that covers them](#kinds).

A modified managed copy requires snapshot-first consent before it can be
discarded. An empty selection has its own confirmation. Collect edits into source
when you want to keep them there. Review returned snapshot paths, retention and
restore commands; restore replaces the destination as a whole.

An incomplete switch retains its target diagnostics and pending state. Repair
the reported target, then use the pending banner's **Sync now** action. Even an
up-to-date preview offers an explicit sync to settle pending state. Missing or
unusable active definitions offer **Choose profile** and **All skills** repairs;
there is no silent fallback.

See the [profile command](/docs/reference/commands/profile),
[filtering reference](/docs/reference/filtering#profiles) and
[backup and restore guide](/docs/how-to/daily-tasks/backup-restore).
