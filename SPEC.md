# DropTrace spec

What the app does, for version 0.3.12, checked against the source on Dec 22, 2026. Everything here comes from reading the code. Anything that couldn't be confirmed from the code is marked **unverified**. What changed in each version is in [CHANGELOG.md](CHANGELOG.md), and where each one stands is in [STATUS.md](STATUS.md).

0.3.12 is waiting on a test before it reaches `main`. Until then the source here is 0.3.10, without the parts marked **(0.3.11)** or **(0.3.12)**. 0.4.0 changes how the window looks, so Views needs another pass when it lands. Checks, outages and reports work the same in it.

## What it does

DropTrace is a native Windows app (Go, Win32 through `syscall`, GDI/GDI+ drawing, no browser engine) that checks the internet connection every few seconds, logs each outage, and labels its **likely cause**:
- this PC
- the router
- the internet provider or modem
- website lookups (DNS)
- unclear

It runs in the tray, keeps history only on the PC, and makes a PDF or CSV report to send to an internet provider.

## Views

The window has four tabs: **Live, History, Report, Settings**. Closing the window hides it to the tray. The first time, a notice says "DropTrace is still logging". The tray menu has **Open DropTrace** and **Exit**.

### Live
- **Status card:** a headline and detail line for the current state. The states are:
  - starting
  - online: "Your internet is working."
  - checking: a failed check, waiting to reconnect, or coming back
  - outage: the headline for the likely cause
- **Response figure:** the latest response time, in the card's top-right corner.
- **Path:** This PC → Router → Internet → Website lookups. Each stop is up, down or unknown, with a short detail such as "Answering in 2 ms", "Slow to answer, likely a busy connection" **(0.3.12)**, "Ignores these checks, which is normal for some routers", or "None of 3 public servers answered".
- **Graph:** internet response time over the last 2 minutes (up to 240 points). The scale is picked from the 95th-percentile reading, so one slow reading doesn't flatten the graph. Steps are 20/50/100/200/500/1000/2000/5000 ms.
- **Footer:** checks run every second while the window is open and every 3 seconds in the tray.

### History
- **Period:** 7, 30 or 90 days. The default is 30.
- **Figures:**
  - outage count
  - total downtime
  - longest outage
  - "available while monitored" (uptime %)
  - time monitored
- **Day strips:** one row per day, with outages marked by time of day. Days with no monitoring are shown as such.
- **Outage list:** Started, Length, Likely cause. No column headers.

### Report
- **Fields:** name, internet provider, account (all optional). Period: 7, 30, 90 days or 1 year; the default is 30.
- **"Include all outages, not only provider-side ones":** off by default, so the report lists provider-side outages only.
- **Save PDF report:** US Letter, standard PDF fonts, built by the app itself. It has:
  - a title and the period
  - the customer, provider and account lines
  - summary figures
  - an outage table
  - a "How this was measured" paragraph naming 1.1.1.1, 8.8.8.8 and 9.9.9.9, and saying provider-side means the router answered but no public server did
  - a count of the outages left out
- **Save CSV:** columns Start, End, Duration (seconds), Likely cause, Evidence, Note. The CSV always includes every outage in the period; the provider-only filter applies to the PDF only.
- **Support on Ko-fi:** shown only when the build sets `DonateURL`. The Store build does.

### Settings
Two cards.

**Left card:**
- **Startup.** When packaged: a "Manage startup in Windows Settings" button that opens `ms-settings:startupapps`. When unpackaged: a "Start DropTrace with Windows" checkbox.
- **"Notify me when an outage ends"**, on by default. It shows how long the outage lasted and its likely cause.
- **Appearance:** Match Windows, Light or Dark. It follows Windows high contrast mode.
- **A plain-words privacy note:** what's checked, and that no data is sent.

**One-time rating question (0.3.11):** a box with Rate it / Send feedback / Not now. It shows once ever, whatever the person picks. It appears when a PDF report is saved (before the PDF opens), or when the window is opened after 7 days with logging and no outage open. `review-prompt.txt` is written in the data folder before the box opens, and if it can't be written the box isn't shown. Uses a TaskDialog, or a Yes/No/Cancel message box if TaskDialog isn't available. Not shown on a CSV save.

**Right card (Data & About):**
- **Delete history:** asks for a second click to confirm. An outage that's still open is kept.
- **Exit DropTrace.**
- **Support on Ko-fi:** when `DonateURL` is set.
- **A short DropTrace Pro blurb**, with **See DropTrace Pro** (opens the Store page `ms-windows-store://pdp/?ProductId=9PDG877VL6GP`).
- **More from Second Shift.**
- **Rate & review (0.3.11):** opens the Store review dialog, `ms-windows-store://review/?ProductId=9P0S0B1RCX70`.
- **Send feedback (0.3.11):** asks how to send it: open the feedback page (`secondshift.software/feedback/?app=droptrace`), copy support@secondshift.software to the clipboard, or open the email app with the subject "DropTrace <version> feedback". Nothing else goes in the email. 0.3.10 opens the feedback page.
- **About:** the support@secondshift.software line and the version. Unpackaged copies also show where history is stored.

### Notifications
- **When an outage ends**, if turned on: "Your connection is back", with its length and likely cause.
- **At startup**, after 5 seconds, if needed:
  - "DropTrace history problem", when history couldn't be opened or saved.
  - "History restored from a backup", when the main file was damaged and the backup was loaded.

## How checks run

Code: `checks.go`, `monitor.go`, `net_windows.go`.

### Timing
- Every **1 second** while the window is open or the connection isn't online. Every **3 seconds** from the tray.
- Each round has an 8-second time limit.

### One round
1. **Route.** Ask Windows for the best route to 8.8.8.8 (`GetBestRoute`). Then check that route's adapter still has a link (`GetIfEntry2`: operational status and media state).
   - No route, or the link is down: the round ends there as "no route", and "link down" is noted.
2. **Light check** (most rounds). Ping the router and **one** public server at the same time. The server rotates through 1.1.1.1, 8.8.8.8 and 9.9.9.9. Each ping waits up to 900 ms.
   - If the public server answers, the round is done.
   - The router's state comes from this round's ping **(0.3.11)**. Before that, a router that stopped answering could keep showing as up until the next full check. If the router answered pings in the last full check and doesn't now, a full check runs to decide. A router that never answers pings keeps the last full check's answer (from TCP) until the next full check.
3. **Full check.** Runs on the first round, after any failure, when the router address changes, or every 30 seconds. All parts run in parallel:
   - **Router:** ping (1.5 s wait). If there's no reply, try a TCP connection to the router on port 80, then 443. A refused connection counts as "there".
   - **Internet:** ping all three public servers (1.5 s each); any one reply counts. If none reply, try a TLS handshake to each on port 443 (names one.one.one.one, dns.google and dns.quad9.net; 3 s limit; the certificate isn't checked and no data is sent). TLS time isn't graphed.
   - **Website lookups:** look up www.microsoft.com, www.cloudflare.com and dns.google with `DnsQuery_W`, skipping the Windows cache. Any one success counts.
     - **(0.3.12)** Each check waits up to 5 seconds. A lookup that's still running is joined by the next check, never counted as failed. Lookups count as down only after 3 full checks in a row get no answer while the internet answers. Until then the stop says they're slow, and full checks keep running so a real problem is confirmed or cleared within seconds. Misses while the internet is down don't count.
     - Before 0.3.12, one check with no answer in 4 seconds counted as down, so a big download could show a lookup failure that wasn't real.
4. **Networks that block ping:** if the internet was only reachable by TLS, light checks are skipped and a full check runs every 5 seconds.
5. **False timeouts:** a "timed out" answer that comes back far too soon (under 100 ms, or a quarter of the wait) is retried on another thread up to twice and isn't counted as an answer.

### Deciding the likely cause (`Classify`)

| Internet | DNS | Route | Router | Router has answered before | Cause |
|---|---|---|---|---|---|
| up | up | | | | none |
| up | down | | | | Website lookups (DNS) |
| down | | none | | | This PC or its connection |
| down | | yes | up | | Internet provider or modem |
| down | | yes | down | yes | Router or home network |
| down | | yes | down | no | Router or provider (unclear) |

The router is only blamed after it has answered at least once. Routers it has heard from are saved in `knownGateways`, because many routers ignore pings.

### Outages (`Monitor.Step`)
- **Opening:** 2 failed rounds in a row open an outage, starting at the first failure.
- **Closing:** 2 good rounds close it, ending at the first good round. One good round doesn't split an outage.
- **Grace periods:** none for 15 s after start or 30 s after waking, so the network can reconnect.
- **Sleep:** a gap of more than 30 s between rounds (or the clock going backwards) means the PC slept. An open outage ends at the last check before the gap, with a note. Wall-clock time is used, because Windows' monotonic clock stops during sleep.
- **Time per cause:** each outage adds up seconds per cause. The cause saved is the one with the most seconds. If the cable or adapter link dropped during the outage, the cause becomes "This PC" (`LinkLost`).
- **Crashes:** if the app or PC stopped mid-outage, it's closed on the next start at its last-seen time, with a note.

## Data saved

### Folder
- **Store install:** `%LOCALAPPDATA%\Packages\<family name>\LocalState`, found with `GetCurrentPackageFamilyName`.
- **Unpackaged:** `%LOCALAPPDATA%\DropTrace`.
- **Override:** `DROPTRACE_DATA`.

The working folder is set to the data folder at start.

### Moving history from older versions
- **Store install, first run of 0.3.10 or later:** copies `history.json` (and `.bak`) from `%LOCALAPPDATA%\DropTrace` into the package folder, once. It never overwrites and never deletes the old copy.
- **Unpackaged copy:** moves `%LOCALAPPDATA%\Dropline` (the app's old name) to `%LOCALAPPDATA%\DropTrace` if the new folder has no history. It refuses to start while an old "Dropline" window is still running.

### Files

| File | What |
|---|---|
| `history.json` | All history (format below). Indented JSON. |
| `history.json.bak` | Copy written at most once an hour |
| `history.json.tmp` | Temporary file during a save |
| `history.json.damaged-<unix time>` | A history file that couldn't be read, kept aside before the backup is loaded |
| `review-prompt.txt` | The date the one-time rating question was shown. Not removed by Delete history. |
| `droptrace.log` | Log. Deleted and started over when larger than 1 MB at startup. |

### `history.json` fields
- `version` (1), `nextId`
- `outages[]`: `id`, `start`, `end`, `lastSeen`, `cause`, `causeSeconds`, `gateway`, `note`, `linkLost`
- `monitoredSecondsByDay`: local date → seconds
- `knownGateways`
- `notifyOff`
- `theme`: "system", "light" or "dark"

No limit on age; history is kept until the person deletes it.

### Saving
- **When:**
  - right away for a new outage, a closed outage, a new router, or a setting change
  - within 15 s while an outage is open
  - within 1 minute for monitored time
- **How:** write a temp file, sync it, rename it over the old one.
  - If the rename fails, `MoveFileExW` with REPLACE_EXISTING, COPY_ALLOWED and WRITE_THROUGH.
  - If that fails too, write the file in place.
  - Each fallback is logged.
- **Bad history never stops the app from starting:**
  - Can't create the folder: the session isn't saved, and a notice says so.
  - History can't be read because of permissions: it starts empty and doesn't save over the file.
  - History is damaged: the file is moved aside and the backup loaded.
  - Saving fails: it keeps trying.

### Other
- **Windows startup (unpackaged):** `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, value `DropTrace` = `"<exe>" --background`. It's refreshed at start in case the exe moved, and an old `Dropline` value is moved over.
- **Single instance:** mutex `Local\DropTraceSingleInstance`. A second copy shows the running window instead.

## Network calls

All checks go straight to the targets below. **DropTrace sends no history, names or identifiers anywhere.**

| What | Where | Why | How often |
|---|---|---|---|
| ICMP echo (payload "droptrace") | The router (default gateway) | Is the router answering | Each round: 1 s with the window open, 3 s in the tray |
| ICMP echo | One of 1.1.1.1, 8.8.8.8, 9.9.9.9 (rotating); all three on a full check | Is the internet reachable, and how fast | Each round; all three at least every 30 s and after failures |
| TCP connect, ports 80 then 443 | The router | Routers that ignore ping | Only on a full check when the router ping got no reply |
| TLS handshake, port 443 | 1.1.1.1, 8.8.8.8, 9.9.9.9 | Networks that block ping | Only on a full check when no public ping replied; every 5 s on such networks |
| DNS A lookups, skipping the cache | www.microsoft.com, www.cloudflare.com, dns.google, through the PC's DNS servers | Are website lookups working | Each full check (at least every 30 s) |
| Opens in the browser or Store, when clicked | `ko-fi.com/SecondShiftSoftware` (when set), `secondshift.software/feedback/?app=droptrace`, the Store review dialog, a `mailto:support@secondshift.software` email, `secondshift.software`, the DropTrace Pro Store page, `ms-settings:startupapps` | Links the person chooses | Only when clicked |

No update check, telemetry or crash reporting.

## Store and packaging

- **Store:** product ID `9P0S0B1RCX70`, identity `SecondShiftSoftware.DropTrace`, publisher `CN=99E878A2-BD8A-4E4C-AF40-D5F05D1B37E3` ("Second Shift Software").
- **Built with** `packaging/build-msix.sh`, run with `IDENTITY_NAME`, `PUBLISHER`, `PUBLISHER_DISPLAY` and `VERSION` (four parts ending in `.0`). `DONATE_URL` defaults to `https://ko-fi.com/SecondShiftSoftware` (0.3.11 on; the script in 0.3.10 still has an older address). It uses Go 1.27.4 and `makemsix`.
- **The package holds:**
  - `DropTrace.exe`
  - a copy named `DropTraceStartup.exe`, used by the startup task. Windows can't pass `--background` to a startup task, so the app treats being launched under that name as a background start.
  - the assets
- **Manifest:**
  - Desktop only, minimum Windows 10.0.19041.0.
  - `runFullTrust` capability.
  - Startup task `DropTraceStartup`, off by default; the person turns it on in Windows Settings.
- **Build tags (test builds only):**
  - `droptrace_sim`: fake network results from `sim.json` in the data folder.
  - `droptrace_packaged_test`: the packaged interface without a package.
  - `droptrace_fps`: a frame-rate counter.
- **Public source:** `FlagPoleOG/DropTrace` on GitHub. 0.3.10 was pushed Dec 5, 2026. Only v0.3.1 has a GitHub release.

## Tests

- 49 tests that run on any OS, and 4 more that need Windows.
  - **`droptrace_test.go`:** outage logic, sleep and grace handling, cause rules, crash recovery, damaged history, reports and CSV, check scheduling, ping/TLS fallback, graph scale, the Dropline move, false ping timeouts, slow website lookups, unplug handling, theme storage, safe saves and fallbacks, never failing to start, the one-time history import, and the router state in light checks (stale "up" and ping-blocking routers).
  - **`review_test.go`:** the rating question shows only once, feedback and review links, monitored day count.
  - **`ui_windows_test.go`** (Windows only): palette choice and contrast, high contrast colors, color mixing.
- **Run:** `gofmt -l .`, `go vet ./...`, `GOOS=windows go vet ./...`, `go test ./...`. The Windows tests run under Wine or on Windows.

## Known gaps

- **Likely causes, not proof.** DropTrace can't tell a modem from the provider's network.
- **Resizing is likely slow on large, high-DPI screens.** On each resize step, the window moves every button one at a time (including ones on hidden pages) and draws each card's soft shadow over the card's whole area. **Unverified** on real hardware.
- **No pause, VPN handling, quiet hours or outage-start alerts.** By design for the free app.
- **History never shrinks** unless the person deletes it.
- **CSV doesn't follow the provider-only filter.** The PDF does.
- **Rate & review and the Send feedback box not checked on Windows** (**unverified**): built and vetted for Windows, but not run yet.
- **Store-install import path not checked on a real install.** 0.3.10's move from the shared folder to the package folder was tested with code and Wine, not on a real Store install (**unverified**).
