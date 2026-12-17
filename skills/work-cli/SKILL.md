---
name: work-cli
description: "Use when operating a repo-local `.work/` tracker with the `work` CLI (v0.4+): create, set, claim, ask/answer, finish and list items, check a store, render the board, or migrate an older store. Do not use for changing the work CLI implementation or redesigning the `.work/` convention."
---

# Work CLI (v0.4+)

`work` is a local-first tracker: one YAML file per item in `.work/items/`.
Run `work --help` and read the repo README for the full command list. This
skill covers how an agent should operate it.

## Rules

- Pass `--actor <name>` (or set `WORK_ACTOR`) on every write. Without it a
  write is not checked against claims.
- Write through `work new` / `work set` / `work done`. Do not hand-edit item
  files unless `work` cannot express the change; run `work check` afterwards.
- `set` only accepts declared fields; an unknown key fails and lists the
  known ones. Look at `.work/config.yaml` `fields:` first.
- `status` is lifecycle only: `ready`, `active`, `blocked`, `done`,
  `cancelled`. Who holds an item is `claimant`; what it waits on is
  `blocked_on` + `ask`.
- Never run a v0.3.x `work` against a store that v0.4 has written or
  migrated: it drops keys it does not know and has no claim handling.

## Daily loop

```sh
work ls                          # open items; -w 'key=a|b' to filter, -a for all
work new "title" epic=api        # prints the new id
work claim W-0007                # you become claimant for 4h; ready -> active
work set W-0007 next="..." link+=https://... label+=x
work ask W-0007 "Ship it?" --options "ship|wait"   # blocks on owner
work answer W-0007 1             # records the answer, back to active
work done W-0007 "one-line result"
work release W-0007              # drop a claim without finishing; back to pre-claim status
work brief W-0007                # hand-off summary for another agent
work check                       # exit 1 on any invalid file
work board                       # static HTML
```

- A claim held by someone else refuses your write; do not use `--force`
  unless the claimant is gone and the owner agreed. Claims expire after
  4h by default (`--for 2d` for longer, `--for 0` for no expiry);
  claiming an item you already hold warns and renews the expiry.
- `done` refuses a cancelled item. Reopen it with `set status=active`.
- Filters: `key=a|b`, `key=` (empty), `key!=a`, `key~text`.

## Replaced commands (v0.3 -> v0.4)

| v0.3 | v0.4 |
| --- | --- |
| `work inbox add "x"` | `work new "x"` |
| `work triage accept IN-1` | gone; items start `ready` |
| lease claim / renew | `work claim` (4h by default), claim lives on the item |
| `--type`, `show --policy`, scaffolds | gone; declare `fields:` and `rules:` in `config.yaml` |
| `version --check` | gone (no network) |

## Migrating an old store

1. Commit the store (`leases/` is often git-ignored: copy it aside).
2. `work migrate --dry-run`, read the list, then `work migrate`.
3. `work check`. From now on only v0.4+ may write this store.

Do not change `cmd/work`, `internal/work` or `internal/workcli` from this
skill; those live in `gh-xj/work-cli`.
