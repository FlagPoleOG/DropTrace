# DropTrace status

One short page on where the app stands. Read it first; update it at the end of each work session.

## Current version and state
- Source on `main`: 0.3.10 (Dec 5, 2026). The 0.3.11 source and the 0.3.12 fix are in the open PR from `claude/project-thread-gw8m66`.
- 0.3.11 (feedback buttons, router state fix in light checks, Live pill fix) was approved for the Microsoft Store on Dec 10.
- 0.3.12 (Dec 16): fixes false "website lookups failing" during heavy downloads. Test exe built; waiting on Chandler's test before a Store package.
- Which version is live on the Store right now: not confirmed here.

## In progress
- Testing 0.3.12, then packaging it for the Store.

## Next up
- Nothing else is queued in this repo. DropTrace Pro changes that start in the free app get ported to Pro.

## Decisions made
- Free app, supported by Ko-fi.
- Native Win32 only. No browser engines or WebView.
- Honest wording: "likely cause", never proof.
- Website lookups count as down only after 3 full checks in a row get no answer while the internet answers. A lookup still running is joined, never counted as failed.
- `PRIVACY-PRO.md` here is DropTrace Pro's public privacy policy. Keep it in step with Pro's own policy.
- Test every Store release on a clean Windows install first.
- Commits are made as FlagPoleOG.

## Open questions
- Store status of 0.3.11 (unconfirmed).
- Only v0.3.1 has a GitHub release and tag; later versions don't.

## Last updated
2026-12-16
