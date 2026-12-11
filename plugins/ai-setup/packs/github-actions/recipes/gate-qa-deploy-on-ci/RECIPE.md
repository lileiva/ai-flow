# Gate QA deploys on CI

Fixes `github-actions/qa-deploy-gated-on-ci`: a QA or staging deploy that a
push starts without waiting for CI ships commits whose tests never passed.

The check's evidence names each deploy workflow that is not gated. Change only
those workflows and the CI workflow they wait for.

## Preferred variant: call CI and deploy after it

The deploy workflow runs CI itself and deploys only once CI succeeded, on the
exact commit CI tested. It also works when the deploy job calls a reusable
workflow from another repository.

1. Make CI callable: add `workflow_call:` to the `on:` of the CI workflow, and
   keep its other triggers. When `on:` is a string or a list, rewrite it as a
   map first (`on: [pull_request]` becomes `on: {pull_request: {}, workflow_call: {}}`).
   See `templates/ci-workflow-call.yml`.
2. In each deploy workflow from the evidence, add a job that calls CI and make
   every deploy job need it:

   ```yaml
   jobs:
     ci:
       uses: ./.github/workflows/ci.yml
     deploy:
       needs: [ci]
       # the existing deploy job, unchanged
   ```

   A deploy job that already has `needs:` gets `ci` added to its list. If CI
   reads secrets, give the `ci` job `secrets: inherit`. See
   `templates/deploy-needs-ci.yml`.

The templates show the end state for a repository with one CI workflow at
`.github/workflows/ci.yml` and one staging deploy at
`.github/workflows/deploy-staging.yml`. In any other repository, apply the same
two edits to the existing files; do not replace them.

## Alternative variant: start the deploy when CI completes

Replace the deploy's `push` trigger with `workflow_run` on the CI workflow and
deploy only when CI succeeded:

```yaml
on:
  workflow_run:
    workflows: [CI]
    types: [completed]
jobs:
  deploy:
    if: github.event.workflow_run.conclusion == 'success'
```

Check out and deploy `github.event.workflow_run.head_sha`: a `workflow_run`
run uses the workflow file of the default branch, and its `GITHUB_SHA` is the
default branch's head, not the commit CI tested. Without the `if:`, the check
reports the deploy as only partly gated.

## Check the result

```sh
ai-setup audit . --offline --check github-actions/qa-deploy-gated-on-ci
```

The recipe is done when the check passes.

## Pull request

Title: `ci: deploy to QA only after CI passes`. The body names the deploy
workflows the check flagged, the variant applied, and the check's status
before and after.

## Rollback

Revert the pull request: the deploys go back to starting on push.
