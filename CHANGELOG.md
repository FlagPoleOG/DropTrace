# DropTrace changelog

Newest first.

## 0.4.2 (Dec 22, 2026, not released yet)

- **Pages draw all the way after a small repaint.** The dot beside "Checking every second" repaints a small corner every second. On a real PC, GDI+ could keep that corner's limits, so the next page only drew part of itself and the old page showed through, such as Settings' words on the Live page. Every drawing now starts from a clean state. New tests copy how GDI+ behaves on a real PC.
- Opening a second, different copy says that another one is already running and how to close it. Before, the older copy just came to the front.

## 0.4.1 (Dec 22, 2026, not released)

- Words in the outage list are drawn where they belong on every PC. Each row is drawn on its own and copied into the list.

## 0.4.0 (Dec 22, 2026, not released)

- **A new look.** The connection's path runs across a field of color: mint when it works, yellow while a failed check is repeated, red in an outage. The headline always says the same thing.
- Dim the color is a theme in Settings.

## 0.3.12 (Dec 16, 2026, not released yet)

Stops reporting failed website lookups when a busy connection only slows them down, such as during a big download.

- A lookup that's still running is joined by the next check instead of counting as failed.
- Each check waits up to 5 seconds for an answer instead of 4.
- Lookups count as down only after 3 full checks in a row get no answer while the internet answers. Until then the Website lookups stop says they're slow.
- Misses during an internet outage don't count toward that.

## 0.3.11 (Dec 10, 2026)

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
