---
name: setup
description: >
  Applies one ai-setup recipe to the current repository and opens exactly one
  pull request that closes the gap the audit found, after the recipe's check
  passes on the branch and the user confirms the diff. Out-of-repository
  recipes only produce instructions for a human.
argument-hint: <recipe-id> [--enforce]
disable-model-invocation: true
---

# ai-setup setup

Applies the recipe the user named, `/ai-setup:setup <recipe-id> [--enforce]`,
to the repository in the working directory: one recipe and at most one pull
request per run. The audit (`/ai-setup:audit`) names the recipe for each gap.

Run each block below as its own Bash call from the repository root; the calls
share no shell state. Every git and GitHub step goes through the plugin's
`setup.sh`, which holds the rules that keep them safe: never run `git commit`,
`git push` or `gh pr` yourself.

## 1. Read the recipe

```sh
CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" sh "${CLAUDE_PLUGIN_ROOT}/scripts/setup.sh" show $ARGUMENTS
```

It prints the recipe's id, title, scope, modes, the checks it fixes and the
path of its `RECIPE.md`, and changes nothing. An unknown or missing recipe id
ends with the list of recipes: show it and stop.

Read the `RECIPE.md` it names with the Read tool, then:

- `scope: out-of-repo`: go to section 6. Nothing in the repository changes.
- `ai-flow: .ai-flow.json found`: the repository uses ai-flow. If the
  `/ai-flow:flow-new` skill is available in this session, offer to run the
  recipe as an ai-flow change instead, described from `RECIPE.md`. If the
  user accepts, invoke `/ai-flow:flow-new` with that description and stop
  here. Otherwise, or without ai-flow, go on: this skill needs nothing from
  ai-flow.

## 2. Start the recipe's branch

```sh
CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" sh "${CLAUDE_PLUGIN_ROOT}/scripts/setup.sh" start $ARGUMENTS
```

The script checks that a pull request can be opened before it creates a
branch: `gh` is signed in, the repository root is the working directory, the
working tree is clean, the default branch is checked out with nothing
unpushed, and no branch or open pull request for the recipe exists yet. When
one of them fails it stops with a `setup.sh:` message on stderr and creates
nothing; show that message to the user. If `gh` is not signed in, ask the user
to run `gh auth login` and to start the skill again. The script never fetches,
so a pull request merged on GitHub is unknown to it until the user pulls: when
the message says to run `git pull`, ask the user to pull and to start the
skill again.

On success it is on the new branch and prints the plan: the recipe, its
`RECIPE.md`, the `mode`, the `branch`, one `template:` line per template for
that mode (source, then target path), and each check with its current status
and the status the mode wants. If it prints `nothing to do`, the repository
already meets the recipe: say so and stop.

## 3. Apply the recipe

Follow `RECIPE.md` for the printed mode. For each `template:` line, copy the
template to its target when the target does not exist; when it does, edit the
existing file as `RECIPE.md` describes instead of replacing it. Change only
what `RECIPE.md` and the check's evidence point at, and do not commit: the
publish step does that.

## 4. Check the result

```sh
CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" sh "${CLAUDE_PLUGIN_ROOT}/scripts/setup.sh" check
```

It audits the repository offline with only the recipe's checks and compares
each status with what the branch's mode wants. It ends with `check passed`
when every one matches; then go to section 5. Otherwise it exits non-zero
and prints the Markdown report with the evidence: fix what the evidence
names, following `RECIPE.md`, and check again.

Apply and check at most three times in total. If the third check still does
not pass, stop: open no pull request, push nothing and commit nothing. Tell
the user which check failed and what its evidence says, and leave the branch
and its changes in place for them to inspect or discard.

## 5. Show the diff and open the pull request

```sh
CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" sh "${CLAUDE_PLUGIN_ROOT}/scripts/setup.sh" diff
```

Show the user the whole change, new files included, and the check's result.
Ask the user to confirm before anything leaves the machine. Run the publish
block only after the user confirms; if they ask for changes, make them and go
back to section 4.

Write the pull request's title and body from the `Pull request` section of
`RECIPE.md`: the gap the check reported, its status before and after, the
variant applied, how to roll back and, in advisory mode, that the enforce pull
request follows. Put the title in place of `<pull request title>` (no single
quotes in it) and the body in place of `<pull request body>`:

```sh
CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" sh "${CLAUDE_PLUGIN_ROOT}/scripts/setup.sh" publish '<pull request title>' <<'BODY'
<pull request body>
BODY
```

It checks the recipe once more and opens no pull request unless the check
passes. Then it commits the change with the title as message, pushes the
recipe's branch to `origin` and opens exactly one pull request against the
default branch with `gh pr create`. It refuses when a pull request from the
branch is already open. Give the user the pull request's URL. The skill never
merges the pull request and never pushes to the default branch; reviewing and
merging is the user's call.

## 6. Out-of-repository recipes

A recipe with `scope: out-of-repo` changes GitHub settings (environments,
reviewers, branch protection, secrets), not files. Its instructions are for a
human with admin rights: present the steps of `RECIPE.md` to the user,
including the UI path and any `gh api` command it shows, and never run those
commands yourself. Run neither `start` nor `publish`. File the instructions as
an issue with `gh issue create` only if the user asks for it; an issue changes
no setting. End with the check that verifies the setting once a human has
applied it: it reads GitHub settings, so it runs in `/ai-setup:audit` with
`gh` signed in.

## Advisory first, then enforce

A recipe with both modes (such as `secret-scanning`) goes in advisory first:
the first pull request adds the change without blocking anyone, and the check
then reports the advisory status. Run the skill again later, once that pull
request is merged: the script sees the advisory change on the default branch
and starts the enforce mode on its own branch, which ends in a separate pull
request. `--enforce` skips the advisory step only when the user asks for it.

## If the launcher fails

Every step runs ai-setup through the plugin's launcher, which verifies the
binary against the checksums committed in the plugin. When it cannot, the step
stops with an `ai-setup:` message on stderr: show it to the user as it is.
`no release yet` means this plugin version has no published binary;
`checksum mismatch` means the download does not match the committed checksums
and was refused: never work around it. The user can build ai-setup or
download it themselves and set `AI_SETUP_BIN` to its path before starting
Claude Code. Say that it skips the checksum verification, so it is for
development or offline use, and that the choice is theirs: never set it
yourself.
