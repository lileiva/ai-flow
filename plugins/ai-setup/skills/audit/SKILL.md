---
name: audit
description: >
  Audits the current repository's AI-assisted delivery setup with ai-setup and
  presents its score out of 10 per layer (CI, coverage, escape hatches,
  secrets, QA deploys, prod protection, post-deploy verification, agent
  context), its coverage and the recipes that close each gap. Use when the
  user asks how ready a repository is for AI agents, wants an ai-setup audit
  or score, or asks what to fix first. Read-only.
---

# ai-setup audit

## 1. Run the audit

```sh
tmp=$(mktemp -d)
if gh auth status >/dev/null 2>&1; then set --; else set -- --offline; fi
CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" sh "${CLAUDE_PLUGIN_ROOT}/scripts/ai-setup" audit "$PWD" "$@" --json "$tmp/report.json" --md "$tmp/report.md" &&
  echo "JSON report: $tmp/report.json" &&
  cat "$tmp/report.md"
```

Run it from the root of the repository to audit; for another directory the
user names, replace `"$PWD"` with its path. The block is one Bash call: it
picks the mode, writes both reports to a fresh temporary directory outside
the repository and prints the Markdown report.

- With `gh` signed in, the audit also runs the extended checks, which read
  repository settings through the GitHub API. Otherwise it runs `--offline`.
- On success the output starts with the JSON report's path, followed by the
  Markdown report. Read the JSON with the Read tool only when you need a
  detail the Markdown leaves out.

## 2. If the audit fails

The block prints nothing on stdout when the launcher or the audit fails.
Show the user the `ai-setup:` message from stderr as it is, then explain it:

- `no release yet`: this plugin version has no published binary yet.
- `checksum mismatch`: the downloaded binary does not match the checksums
  committed in the plugin, so the launcher refused to run it. Never work
  around it; suggest retrying later or reporting it.
- `unsupported platform`, or neither `sha256sum` nor `shasum` installed: the
  launcher cannot get a binary it can verify on this machine.
- A download error: no network, or GitHub unreachable.
- Any other `ai-setup:` message (an invalid `.ai-setup.json`, for example)
  comes from the audit itself; point at the file it names.

For the launcher failures, the user can build ai-setup or download it
themselves and set `AI_SETUP_BIN` to its path before starting Claude Code.
Say that it skips the checksum verification, so it is for development or
offline use, and that the choice is theirs: never set it yourself, and never
download a binary on your own.

## 3. Present the report

Lead with the numbers, as the report states them; never recompute a score.

- **Score**: the offline total out of 10. When the run was extended, give
  the extended total next to it and say the ratchet only ever compares the
  offline one.
- **Coverage**: how many of the 8 layers had a check that scored (the
  `coverage N/8 layers` figure). A layer without coverage is not a zero: say
  nothing measured it.
- **Layers**: the table, lowest scores first in your summary.
- **Gaps**: each `fail` and `warn` finding with its evidence. When a finding
  names a recipe, offer `/ai-setup:setup <recipe-id>` with that id, which
  opens a pull request that closes the gap. Findings without a recipe need a
  manual fix; say what the evidence points at.
- **Unavailable**: checks that did not run, each with its missing
  requirement (for example `gh` or `network`), and what would let them run.
- **Disabled** checks with their justification, and any warnings, as listed.

End with the two or three changes that would raise the score the most.

## 4. Offer the ratchet

This skill never writes to the repository: it creates no files, branches,
commits or pull requests, and changes no GitHub settings.

Check whether the repository already has a baseline: `.ai-setup/baseline.json`,
or the path set under `baseline` in `.ai-setup.json`. Without one, explain
adoption in two steps and leave the choice to the user:

1. Record today's offline scores as the baseline and commit the file:

   ```text
   CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" sh "${CLAUDE_PLUGIN_ROOT}/scripts/ai-setup" baseline --update "$PWD"
   ```

   If the user asks you to do it, run that command as its own step after
   this audit and show the new file for them to review and commit.
2. Add the ai-setup action to CI, pinned to the commit of a release tag, so
   every pull request runs the audit and fails when a score drops below the
   baseline:

   ```yaml
   jobs:
     ai-setup:
       runs-on: ubuntu-24.04
       permissions:
         contents: read
       steps:
         - uses: actions/checkout@<commit sha of the checkout release>
           with:
             persist-credentials: false
         - uses: lileiva/ai-flow/plugins/ai-setup@<commit sha of the ai-setup--v<version> tag>  # ai-setup--v<version>
   ```

With a baseline in place, say so: the action's ratchet compares each pull
request against it. Do not run the ratchet here.
