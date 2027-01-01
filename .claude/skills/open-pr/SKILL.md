---
name: open-pr
description: Finish a task from TASKS.md and open its pull request - checks, branch, title, body, watching CI, and rebasing stacked work after a merge. Use when a change the owner asked for is ready.
---

# Open a PR

When the owner asks for a change, open its PR once it's ready, without asking again.
Merge only if the owner gives permission for that PR.

1. **One concern.** Move anything else to its own PR.
2. **Tracking:** delete the finished line in `TASKS.md` and its brief, and fix links to
   the brief. Add new owner work to `OWNER_TASKS.md`, new decisions to
   `docs/decisions.md`.
3. **`make verify`.** For Terraform, also
   `terraform fmt -check -recursive deploy/terraform`.
4. **Commit title:** `area: what changes`, such as `store: query for the listings in
   one snapshot`. It becomes the squash commit.
5. **Body:** a few lines each.
   - **What:** what changed.
   - **Why:** the problem it solves.
   - **Tested:** what was run, and what wasn't. A new test should fail without the
     change.
6. **After opening:** see it through without asking the owner whether to. Watch CI, mark the
   PR ready when it passes, and answer the one review. If Terraform
   changed, read the plan in the log of the `plan` check. Tell the owner when it's safe to merge, or what's wrong.

## In a cloud session

`gh pr` is refused there. Use `gh api`, with the PR's number for `N`:

```sh
R=repos/jeremydwelch/wow-forever-ah
gh api $R/pulls -f title="..." -f head=<branch> -f base=main -F draft=true -F body=@<file>
gh api $R/commits/<branch>/check-runs --jq '.check_runs[] | "\(.name) \(.status) \(.conclusion)"'
gh api -X POST $R/pulls/N/ccr/ready_for_review
gh api $R/issues/N/comments --jq '.[].body'  # the review, or "No problems found"
gh api $R/pulls/N/comments                   # its inline comments
```

Call `subscribe_pr_activity` after opening it: CI results and the review then wake the
session, so don't poll.

## After a merge

PRs are squash-merged, so the branch's old commits aren't in `main`. Move work stacked
on top, where `<old-base>` is the last commit of the merged branch:

```sh
git fetch --prune origin
git rebase --onto origin/main <old-base> <branch>
```

Run `make verify` again before pushing. A change to code or Terraform also starts a
Release run, which waits for the owner's approval: tell them.
