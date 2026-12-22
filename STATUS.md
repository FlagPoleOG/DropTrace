# DropTrace status

One short page on where the app stands. Read it first; update it at the end of each work session.

## Current version and state
- Source on `main`: 0.3.10 (Dec 5, 2026). The 0.3.11 source and the 0.3.12 fix are in the open PR from `claude/project-thread-gw8m66`.
- 0.4.1 (Dec 22) is the new look, on the branch `claude/project-thread-vwezhn`. It's built on top of 0.3.12 and changes nothing about how checks, outages or reports work. It stays off `main` until 0.3.12 is tested, so 0.3.12 can still ship on its own from commit `77574f7`.
- 0.3.11 (feedback buttons, router state fix in light checks, Live pill fix) was approved for the Microsoft Store on Dec 10.
- 0.3.12 (Dec 16): fixes false "website lookups failing" during heavy downloads. Test exe built; waiting on Chandler's test before a Store package.
- Which version is live on the Store right now: not confirmed here.

## In progress
- 0.4.1 was checked with simulated outages under Wine at 100% and 200%, in every theme. 0.4.1 draws each row of the outage list on its own and copies it over, because on a real PC words in 0.4.0's list could land too low or go missing (seen in FolderTrace, which shares the drawing code). Still to check on a real PC: the title bar color and window buttons, how Segoe UI fits, and CPU and memory use. In the simulated runs it used less of both than 0.3.12.
- Testing 0.3.12, then packaging it for the Store.

## Next up
- Nothing else is queued in this repo. DropTrace Pro changes that start in the free app get ported to Pro.

## Decisions made
- The color across the top is mint, yellow while a failed check is repeated, and red in an outage. The headline and the broken line always say the same thing, so nothing rests on color alone. Dim is a theme in Settings.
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
2026-12-21
