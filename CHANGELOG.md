# DropTrace changelog

Newest first. The Microsoft Store had 0.3.9 as of Dec 10, 2026. [STATUS.md](STATUS.md) has what's waiting.

## 0.3.12 (Dec 16, 2026, waiting on a test)

Stops reporting failed website lookups when a busy connection only slows them down, such as during a big download.

- A lookup that's still running is joined by the next check instead of counting as failed.
- Each check waits up to 5 seconds for an answer instead of 4.
- Lookups count as down only after 3 full checks in a row get no answer while the internet answers. Until then the Website lookups stop says they're slow.
- Misses during an internet outage don't count toward that.

## 0.3.11 (Dec 10, 2026, source not on `main` yet)

- Rate & review, and a choice of how to send feedback.
- One question, asked once ever: rate it, send feedback, or not now.
- The router no longer shows as up for a while after it stops answering.
- The ends of the tab strip draw cleanly.
- The privacy policy covers the new buttons, and the Ko-fi link points to Second Shift Software's page.

## 0.3.10 (Dec 5, 2026)

- A fix for history that couldn't be saved on some PCs. Store installs now keep it in the package's own folder, and saves have a fallback when a rename fails. Older history is copied over once.
- A new look with Light, Dark and Match Windows themes and high contrast support, and a clearer Live screen. (The look first shipped in 0.3.9.)

## 0.3.3 (Nov 3, 2026)

- Fixes for false ping timeouts and the restart lock.
- Blames this PC after a brief unplug.
- Limits the size of the log.
- Links to DropTrace Pro and, later, FolderTrace and Second Shift Software.

## 0.3.1 (Nov 2, 2026)

- First public source, and the only version with a GitHub release.

Before that the app was called Dropline. It still moves a Dropline history over the first time it runs.
