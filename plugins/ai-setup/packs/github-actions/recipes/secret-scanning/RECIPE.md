# Scan pushes and pull requests for leaked secrets

Fixes `github-actions/secret-scanning-in-ci`: no workflow scans new commits
for credentials, so a leaked key reaches the default branch unnoticed.

The recipe adds a gitleaks job in two pull requests, so the first one cannot
block anyone's work:

| Mode | Branch | Change | The check then reports |
| --- | --- | --- | --- |
| advisory | `ai-setup/secret-scanning-advisory` | add the scan; findings do not fail the run | warn |
| enforce | `ai-setup/secret-scanning-enforce` | make findings fail the run | pass |

## Advisory: add the scan

Add `templates/secret-scan.yml` as `.github/workflows/secret-scan.yml`. Its
`gitleaks` job runs on pull requests and on pushes to `main`, scans only the
commits being pushed or proposed (the whole history when the previous commit is
unknown), and has `continue-on-error: true`, so a finding shows in the run
without failing it. Change `branches: [main]` if the default branch has another
name.

The job downloads the gitleaks CLI at the version in `GITLEAKS_VERSION` and
runs it only if the archive's sha256 equals `GITLEAKS_SHA256`. The recipe uses
the CLI rather than gitleaks-action, which needs a license on organization
accounts.

## Enforce: make findings fail the run

In a later, separate pull request, once the advisory scan has run for a while
and its findings are handled, delete the line `continue-on-error: true` from
the `gitleaks` job. If enforce is requested before the advisory scan exists,
add the template and delete that line in the same pull request.

Then a repository admin marks the `gitleaks` job as a required status check in
the branch protection of the default branch. That setting is outside the
repository: the setup skill does not change it.

## Handle findings

- A real secret: revoke and rotate it first; removing it from the history does
  not make it safe again.
- A false positive: add the finding's fingerprint to `.gitleaksignore`, or put
  a `gitleaks:allow` comment on the line.

## Update gitleaks

Set `GITLEAKS_VERSION` to the new release tag and `GITLEAKS_SHA256` to the
`linux_x64.tar.gz` line of that release's `gitleaks_<version>_checksums.txt`.

## Check the result

```sh
ai-setup audit . --offline --check github-actions/secret-scanning-in-ci
```

Advisory is done when the check warns, enforce when it passes.

## Pull request

Titles: `ci: scan for leaked secrets (advisory)` and `ci: fail the run on
leaked secrets`. The body states the mode, the check's status before and after,
and, for advisory, that the enforce pull request follows.

## Rollback

Revert the pull request. Rolling back enforce leaves the advisory scan in
place.
