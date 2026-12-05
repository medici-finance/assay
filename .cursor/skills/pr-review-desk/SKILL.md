---
name: pr-review-desk
description: Deprecated alias of review-desk. Only for an explicit `/assay:pr-review-desk` invocation; it redirects to `/assay:review-desk`.
---
<!-- GENERATED from plugins/assay/skills/pr-review-desk/SKILL.md by deskinstall --harness cursor. Do not edit. -->

# pr-review-desk (renamed to review-desk)

This role was renamed to **review-desk**. Run `/assay:review-desk` instead. The old name stays
an accepted alias everywhere the desk tools read a loop name (stop flags, `DESK_LOOP`, cellctl
role arguments, worktrees, claims), so a window or flag that still uses it keeps working.

This stub is kept for at least one release and then removed; it carries no procedure of its own.

### Stop-flag check

If this window is already running a loop, check the stop flags before redirecting. Both
per-loop lines test the current and the retired name:

```bash
[ -f "$HOME/.config/assay/STOP" ] && echo "STOP flag active — exiting loop" && exit 0
case "$ASSAY_CELL" in ""|*[!a-z0-9-]*) ;; *) [ -f "$HOME/.config/assay/STOP.cell.$ASSAY_CELL" ] && echo "STOP.cell.$ASSAY_CELL active — exiting loop" && exit 0 ;; esac
for n in "$DESK_LOOP" review-desk pr-review-desk; do [ -n "$n" ] && [ -f "$HOME/.config/assay/STOP.$n" ] && echo "STOP.$n active — exiting loop" && exit 0; done
case "$ASSAY_CELL" in ""|*[!a-z0-9-]*) ;; *) for n in "$DESK_LOOP" review-desk pr-review-desk; do [ -n "$n" ] && [ -f "$HOME/.config/assay/STOP.cell.$ASSAY_CELL.$n" ] && echo "STOP.cell.$ASSAY_CELL.$n active — exiting loop" && exit 0; done ;; esac
```

A hit means exit cleanly. With no flag held, run `/assay:review-desk`.
