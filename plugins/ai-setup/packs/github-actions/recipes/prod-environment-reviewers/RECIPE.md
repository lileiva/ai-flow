# Require reviewers before production deploys

Fixes `github-actions/prod-environment-reviewers` and, where a production
deploy job declares no environment, `github-actions/prod-deploy-uses-environment`.

This recipe is **out of repository**. Required reviewers live in the
repository's GitHub settings, not in its files, so the setup skill opens no
branch and no pull request, and it never writes to the GitHub API. It shows
these instructions; a repository admin applies them. If the admin agrees, the
skill may file them as an issue with `gh issue create`.

## 1. Deploy production through an environment

Every production deploy job needs an `environment:` so that GitHub holds it
for approval:

```yaml
jobs:
  deploy:
    environment: production
    runs-on: ubuntu-24.04
    steps:
      - run: ./scripts/deploy.sh production
```

When the deploy job calls a reusable workflow from another repository
(`uses: owner/repo/.github/workflows/deploy.yml@ref`), GitHub does not allow
`environment:` on the calling job. Declare it on the deploy job inside the
reusable workflow, in that repository, and name the environment there.

This is an edit to workflow files: make it in a normal pull request, or in the
reusable workflow's repository.

## 2. Add required reviewers to the environment

In the GitHub UI: **Settings > Environments > production > Required
reviewers**, add the people or teams who approve production deploys, enable
**Prevent self-review**, and save. Under **Deployment branches and tags**,
allow only protected branches.

The same change through the API, for an admin to run (the skill shows it and
does not run it):

```sh
gh api users/<login> --jq .id                  # id of a reviewer
gh api orgs/<org>/teams/<team-slug> --jq .id   # or of a reviewing team

gh api -X PUT repos/<owner>/<repo>/environments/production --input - <<'EOF'
{
  "reviewers": [{ "type": "Team", "id": 1234567 }],
  "prevent_self_review": true,
  "deployment_branch_policy": { "protected_branches": true, "custom_branch_policies": false }
}
EOF
```

Required reviewers on private repositories depend on the GitHub plan; check
GitHub's documentation on deployment environments before relying on them.

## 3. Check the result

The check reads the environment through `gh`, so it runs only in an extended
audit (no `--offline`) with `gh` logged in:

```sh
ai-setup audit . --check github-actions/prod-environment-reviewers
```

It passes once every production environment requires at least one reviewer.
If the environment has another name than `production` or `prod`, list it in
`.ai-setup.json`:

```json
{ "schemaVersion": 1, "options": { "github-actions": { "prodEnvironments": ["live"] } } }
```

## Rollback

Remove the reviewers in **Settings > Environments > production**, or run the
`PUT` above with `"reviewers": []`.
