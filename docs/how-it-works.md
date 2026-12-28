# How VRAM Live tries to keep games away from faulty VRAM

[First run](../README.md#first-run) · [Status guide](status-guide.md) · [Troubleshooting](troubleshooting.md) · [Build and test](../CONTRIBUTING.md)

If a game stores a texture in faulty video memory, you might see a flicker or coloured squares instead. VRAM Live tries to occupy the suspect memory before the game needs it. It keeps those buffers allocated while you play. This is a **hold**.

The **[Learn & hold](#automatic-fault-pattern-learning)** experiment learns which areas fail on your own card. The **[original 3090 Ti hold](#what-runs-automatically)** looks for a particular pattern first seen on one card. Both check fresh allocations for errors while keeping the suspect ones occupied.

Every supported card starts with the same test. VRAM Live allocates video memory through CUDA, writes known patterns and reads them back. A mismatch means the test read a different value from the one it expected. It can reveal corruption during a test without explaining a particular game crash.

## How the app chooses a test

The Windows 11 x64 build needs one CUDA-visible desktop NVIDIA GeForce RTX 30 or 40 series GPU with 8 to 24 GB of VRAM and compute capability 8.6 or 8.9. Laptop models are unsupported. The NVIDIA driver must supply CUDA and NVML. Passing the device checks means the app can attempt a test. Simulations check software behaviour without validating every eligible GPU on Windows.

**One round** combines four CPU passes and 64 GPU sweeps. VRAM Live uses its own 16 MiB buffers, aiming to test up to 85% of the reported VRAM while leaving at least 2 GiB free. Other apps and the driver can reduce the amount available. Each sweep checks one pattern across the sample. More sweeps test more patterns, with no guarantee of touching every physical memory location.

**Learn & hold** starts automatically on eligible cards other than the 24 GB RTX 3090 Ti. Open the app with games and other GPU tests closed. It waits for a quiet GPU and enough free memory for at least half the reported VRAM plus the 2 GiB reserve. A clean first round ends with a blue result and no hold. If errors appear, the app checks whether every fault fits the learning rules and can continue directly to verification in the same session.

**Scan only** is available on those cards under **Controls** or in the tray during learning. Selecting it releases any hold and pauses. **Resume scan** starts one round, releases all buffers and leaves a local report. This mode has no sign-in registration, automatic wake scan, hold or background monitoring. Exiting and reopening the app restores automatic learning. [Interpret the results](status-guide.md#scan-only).

**The original experimental hold** is the default on the 24 GB RTX 3090 Ti. On one card, a group of errors kept returning within a predictable span of allocations. Keeping those buffers allocated might leave fewer errors in the remaining memory. The app tests that idea by checking freshly allocated memory while the suspect buffers are still in use. Matching rules from one card may fail on another. Even an error-free fresh sample cannot show what memory a game will receive.

**A buffer index is an allocation number.** It cannot tell you a chip number or physical page address. The Windows GPU memory manager and driver can change the physical backing of an allocation. Even when the app finds the same error twice, it cannot fence off that address for a game. A failed match or a clean sample cannot rule out faulty hardware.

## Automatic fault-pattern learning

**[Learn & hold](status-guide.md#learn-and-hold)** uses only this session’s repeat counts and comparisons. The same routine is available manually after an **Errors detected** result in Scan only. On the RTX 3090 Ti, it remains optional during an eligible hold or after a failed selection with observed errors. A manual switch releases any current hold and starts a fresh scan. Earlier results never direct a later selection.

### What counts as a pattern?

1. **Find repeatable errors.** The app runs four CPU passes and 64 GPU sweeps. It tracks failures in 1 MiB regions inside each 16 MiB buffer. Every failing region must fail on at least 16 GPU sweeps, including at least four in each half. If a fault only appears in a CPU pass, the app cannot confirm it. A single weak region can stop selection even if another fails constantly.
2. **Check the spread.** Reserve the failing buffers and at least four neighbouring buffers on each side in allocation order. Overlapping margins join into one group. The maximums are four groups, 16 failing buffers and 128 affected regions. A failure too close to the edge of the sample also stops selection.
3. **Size the reservation.** The limit is one tenth of the number of buffers actually tested, rounded down, or 128 buffers (2 GiB), whichever is smaller. If even one failure or mandatory neighbour would have to be dropped, selection stops. On cards other than the RTX 3090 Ti, allow up to eight more buffers per group for extra margin. This is a combined allowance. Take the nearest neighbours across all groups, preferring the lower allocation index for ties. Manual learning on the RTX 3090 Ti still fills the entire budget.
4. **Test fresh memory.** The next round needs a fresh sample at least 90% as large as the first. A single error in fresh memory ends the attempt. During the GPU sweeps the app checks the retained buffers under load, then checks them alone for another 64 sweeps.
5. **Compare both checks with discovery.** Each region must meet the same repeat thresholds in both checks. Each check must share at least one failing sweep with discovery in each half, and the buffer’s combined mask of changed bits must match. Missing evidence, a new error or an inconsistent result prevents a teal hold. The mask covers the whole buffer. It cannot identify individual damaged chips.

A discovery of 800 buffers allows at most 80 held buffers (1,280 MiB). A second round needs at least 720 fresh buffers. These examples assume enough room on both sides of every failure.

| Discovery on a general learning run | Required buffers with margins | Held including extra margin |
| --- | --- | --- |
| One affected buffer | 9 | 17 buffers · 272 MiB |
| Two adjacent affected buffers | 10 | 18 buffers · 288 MiB |
| Two distant affected buffers | 18 | 34 buffers · 544 MiB |

With 319 tested buffers the same distant pair can use only 31 (496 MiB). All 18 mandatory buffers still fit. A third separate group in a 256-buffer sample needs at least 27, exceeding the limit of 25. That attempt stops. The extra margin is a sizing choice, with no guarantee about the underlying physical memory.

### While you play

A teal **Learned hold active** means the checks above passed in this session. Keep the tray app running. The first full recheck of the held buffers starts after about 30 seconds. Subsequent checks run about once a minute. The app spaces out all 64 sweeps during monitoring, but you may still notice a dip in frame rate. Every five minutes it tries a 256 MiB fresh sample if the GPU has been idle and there’s enough room. Skipped samples give no evidence about memory health. A changed pattern or an error in fresh memory ends the hold. [Heat pause](#heat-warnings-and-recovery) keeps the buffers reserved while the card cools. Stop if you see a glitch, a driver reset or an amber or red warning. Windows can still move the underlying memory.

Sleep ends the hold. If a learned hold was active, a detected wake starts learning from scratch when idle. An interrupted scan, failed session or manual pause needs a manual restart. **Scan only** on other cards or **Return to default** on the RTX 3090 Ti releases the buffers and pauses. The next app launch uses your card’s normal mode. Learning does not register itself at sign-in, offer a 60-minute check or automatically retry a heat stop.

## Sign-in and upgrades on the RTX 3090 Ti

Open the extracted executable manually from a permanent local folder. The app checks GPU compatibility and sensor readings before setting up automatic startup. At sign-in, VRAM Live starts in the tray and waits for a quiet GPU. It still needs to find and verify a fresh hold.

VRAM Live records the sign-in choice under `HKEY_CURRENT_USER\Software\VRAMLive`. Its startup command uses the current user's `Software\Microsoft\Windows\CurrentVersion\Run` key. On upgrade, the app can update one recognised older command to point to the new executable. Keeping the entry name lets Windows retain its own startup setting. The app leaves ambiguous or unfamiliar entries alone. If a previously managed entry is removed elsewhere, the app waits for you to switch it on again. See [startup troubleshooting](troubleshooting.md#why-didnt-the-app-start-at-sign-in).

An Off choice made in 3.4 or later persists across upgrades. Earlier versions left no record of turning startup off, so the new default can apply once. Sign-in and automatic updates have separate switches.

## How updates work

**Automatic updates** start Off. Turn them on under **Updates** for background checks at launch and every 24 hours while VRAM Live runs. With the switch off, use **Check now** and decide whether to download. Both paths use the same checks.

Versions 3.8 through 3.11 may show a beta label when updating to 3.12. Those versions read the [older update feed](../release/vram-live.json), which offers the same 3.12 executable. From 3.12, check again to install 3.13.

1. VRAM Live reads [release metadata](../release/stable.json) from the project's `main` branch over HTTPS. For a newer version, it compares the release details with the copy at that Git tag and the published `SHA256SUMS.txt` file.
2. The app checks the Windows ZIP and the executable inside it against their SHA-256 hashes. A mismatch stops the update. These checks depend on GitHub and the publisher’s `willnewcombe/vram-live` repository. Someone who controls the repository and releases could change both the files and the hashes. The app has no independent publisher signature.
3. **Ready for next launch** means the verified app is waiting in memory. Your scan or hold continues. You can leave the update queued for installation on exit or, from 3.10, choose **Update and restart**.

**Update and restart** ends the current test or hold and reopens VRAM Live from the same folder. Close games first. The app checks for a game or fullscreen app in the foreground, but it can miss a running game. Automatic downloads never trigger a restart. After restarting, the app starts a fresh scan in the card’s default mode when idle.

Both options replace only `VRAM-Live.exe` and keep the previous executable as a backup. Your original quick start and checksum files still describe the version you extracted.

The app saves your update choice and pending release information under `HKEY_CURRENT_USER\Software\VRAMLive` in the `Updates` value. If Windows shuts down before a ready update installs, VRAM Live can check that release again and download a fresh copy on the next launch. This one retry also applies to a manual download. If verification fails, the old version can still start. [Upgrade and recovery help](troubleshooting.md#how-do-i-upgrade).

**Privacy** · GitHub and its download service receive your IP address and normal HTTPS request headers. The updater sends no GPU serial number, fault pattern, test results or logs. Scans and reports work offline.

## Reading the hold dashboard

In **Learn & hold**, the map shows **Suspect** and **Reserve** buffers in selection order. A gap can separate two groups. Hover numbers count the items in the selection. The report shows their original discovery numbers. **Controls** shows matching 1 MiB regions, suspect buffers and fault groups.

Before a scan, **Time to result** uses the median of up to five completed scans for the same GPU model, memory size and mode. It adds any remaining wake delay and the time for the remaining quiet readings. The first reading is immediate, then one every two seconds until four in a row pass. A busy reading resets the count and replaces the estimate with the reason for waiting. A new hold always needs fresh evidence.

The tray saves only the matching criteria and durations in `%LOCALAPPDATA%\VRAM-Live\scan-timings.json`, with at most eight groups. An unreadable file leaves the live estimate available. Exit the app and remove this file to reset saved timings. The report’s **CPU pass timings** separates generation, writes, the deliberate wait, reads and comparison. Pattern generation uses up to four threads. Matching 4 KiB pages are compared in full, and pages that differ are checked word by word.

**Overall progress** follows the whole scan. A successful hold requires discovery, verification with fresh memory and a final check of the held buffers. A clean automatic learning scan on a general card can finish after discovery. **Scan only** ends after one round. Slow CPU passes count for more of the bar than individual GPU sweeps. The [time estimate](troubleshooting.md#how-long-until-i-can-play) adjusts to the speed of the scan. Hover over the tray icon to check progress with the dashboard hidden.

During either hold scan, choose **Notify when ready** on **Overview** or in the tray for a single silent notification if the scan reaches an active teal hold. Check the dashboard before launching a game, as the state can change.

**Show dashboard after wake** starts On. VRAM Live saves this preference for the current Windows user in `HKEY_CURRENT_USER\Software\VRAMLive` as `ShowOnWake`. During an automatic rescan it waits for two clear checks of the input desktop and foreground activity before showing **Overview** once without taking focus. Dismissing it keeps it closed for that rescan. This setting controls only the window.

In the default 3090 Ti mode the map shows every selected buffer in allocation order. The usual four rows show 128 buffers. An expanded hold adds a fifth row for up to 32 more buffers. Hover to see a buffer number and its role. Each tile represents 16 MiB. **Main**, **Second** and **Extra** mark observed errors. **Reserve** marks the other selected buffers. A tile can contain more than one faulty 1 MiB region. A buffer number is meaningful only within its session. The map keeps earlier observations, even when a later probe is quiet.

**Controls** shows the most recent main and secondary counts and the highest number of unexpected 1 MiB regions seen together. The short graph beside GPU core shows recent readings. A missing memory temperature sensor displays as N/A. Use Tab, Shift+Tab, Enter or Space for keyboard controls and the left and right arrows to switch tabs. Press F1 for the status guide.

**Teal** means a hold is active and you can try gaming cautiously. A **Partial match** keeps the second region reserved without confirming the second pattern. **Both patterns matched** means the second pattern repeated during a full comparison. Either result can change during play. Stop on any glitch, driver reset or amber or red warning.

## What runs automatically

These steps describe the default hold on a 24 GB RTX 3090 Ti. For the learning mode available on every eligible card, see [automatic fault-pattern learning](#automatic-fault-pattern-learning).

- **Discovery** uses the first 68 sweeps to look for a repeatable group of errors. The main pattern needs at least three strongly failing buffers within a 13-buffer window.
- **Selection** normally keeps 128 consecutive 16 MiB buffers, from 28 before the first strong match through 99 after it. The secondary prediction covers positions 53 to 56 after that match. The selected buffers total 2 GiB, plus driver and application overhead.
- **Shifted hold** is a diagnostic fallback for errors beyond that usual range. Each outlying buffer must show a strong failure or sit immediately next to one that does. A strong failure requires at least 16 sweeps with errors and 32 incorrect words in total. The new range must cover every observed discovery error and both predicted windows, with at least four spare buffers on either side. A shifted hold keeps 128 buffers in a different position and stays amber.
- **Expanded hold** is possible only when a qualifying shifted range needs more than 128 buffers. At discovery, take the full span from the earliest to the latest required position, including both predictions, and add four buffers at each end. Reserve exactly that many buffers, up to 160 (2.5 GiB). No other selection rule changes. A weak isolated fault, a missing margin or a wider span still stops selection. Shifted and expanded holds remain unverified even if those errors disappear during verification. Stop GPU work.
- **Verification** checks fresh memory alongside the selected buffers, then probes the selection on its own. As before, the fresh sample must cover at least 18 GiB and at least 90% of discovery, leaving 2 GiB free. A fresh error ends the attempt. Verification and monitoring can never enlarge the hold. The main pattern must recur in every original main buffer and match at least 75% of its failing 1 MiB regions. Confirming the second pattern requires a shared failing region in both full probes.
- **Monitoring** starts a held probe after about 30 seconds, then normally every minute. A weak result gets another check sooner. The worker tries an extra 256 MiB fresh sample every five minutes when idle. Held probes can affect performance during a game.
- **New errors inside the hold** trigger an amber warning. After 30 seconds below 25% GPU load with at least 18 GiB free and no detected fullscreen activity, the worker samples 1 GiB of fresh memory with eight sweeps, then runs 64 sweeps on the retained buffers. It keeps the warning even if the recheck passes. Up to three attempts are allowed, at least five minutes apart, with one completed automatic recheck per session.
- **Errors outside the hold** in a fresh allocation end the session. Invalid evidence, lost monitoring and a hard temperature stop also invalidate it. A lost main pattern or monitoring gap can trigger one automatic retry when idle. A hard failure needs a deliberate rescan or a new wake cycle.
- **Sleep** invalidates the previous assessment. After a detected wake the app waits 12 seconds, then repeats the normal scan when idle unless you paused it manually. [Dashboard behaviour after wake](troubleshooting.md#does-the-hold-survive-sleep-or-closing-the-window)

**Rescan when idle** releases the current hold immediately and waits to create a new one. **Pause & release** cancels any test. **Run 60-minute check** asks once before repeating full comparisons on the same hold. Close games and other tests first and stay nearby. It may finish after the hour as the last comparison completes. Pause or sleep cancels it.

## Heat warnings and recovery

These are VRAM Live’s own thresholds. A temperature warning alone cannot tell you why a card failed.

| Sensor | Warning | Stop a scan or extended check | Pause an active hold’s tests | Release an active hold |
| --- | --- | --- | --- | --- |
| GPU core | 78 °C | 80 °C | 80 °C | 85 °C |
| Memory, when available | 92 °C | 96 °C | No separate pause | 96 °C |

**During live monitoring**, either hold mode can enter **Heat pause**. The app stops testing memory, keeps the same buffers allocated and continues to read temperatures. The hold is amber and unverified. Stop games and other GPU work. Windows can still move the memory. **Pause & release** is a separate manual action that gives up the buffers.

**Heat recheck** begins after 30 continuous seconds at or below 75 °C core and below 92 °C memory when available. A warmer reading restarts that timer. This check covers the held buffers only. It can run without waiting for an idle desktop. Fresh memory tests still wait for idle conditions. A successful recheck cannot clear earlier extra errors or confirm a previously unconfirmed second pattern. Check **Overview** and wait for teal before trying a game.

**A heat stop** ends the session and releases its memory. It can happen during a heat pause if the core reaches 85 °C or memory reaches 96 °C. Scan only, discovery, initial verification and the optional 60-minute check still stop at 80 °C core or 96 °C memory.

VRAM Live requests silent Windows tray notifications for heat warnings and releases. Windows may suppress them. Automatic alerts leave the foreground window alone. VRAM Live cannot stop other apps or guarantee a warning before temperatures reach a cutoff. **Controls** keeps the last heat stop visible until the app exits.

During default 3090 Ti monitoring a heat stop can start [one cooldown and fresh scan](troubleshooting.md#what-happens-after-a-heat-stop). The previous worker exits and releases its allocations. For 60 seconds, the core must stay at or below 65 °C and memory at or below 80 °C when available. The GPU must also have at least 22,912 MiB free, less than 25% load and no detected fullscreen activity. Starting the scan also requires 60 seconds without user input. The new session rediscovers the pattern from scratch.

Pause cancels recovery. A second heat stop cannot keep the app in a retry loop. Heat during discovery, verification or an extended test, fresh allocation errors and sensor failures do not trigger this recovery. A memory sensor that was never available leaves a gap in monitoring. Losing a previously available reading stops the check.

## How the app checks for games

The Windows worker checks the shell's activity state and the foreground window's size locally. It defers scans and fresh samples when it detects fullscreen activity. For a fresh scan after a heat stop it also asks Windows how long it has been since the last input. These checks use no game or keyboard hooks and record no keystrokes or window titles. A windowed or background game can escape detection. A fullscreen video or presentation can also delay a scan. Keep GPU apps closed during scans.

## After an interruption

A desktop change, fullscreen window, presentation or failed activity query can interrupt a scan. Automatic starts in the original 3090 Ti mode (app launch, sign-in or wake) can make one new attempt after releasing all buffers. The normal four quiet readings are required again. The app records a category and launch trigger locally, without window titles or process names. Manual scans, Scan only, Learn & hold, extended checks and recovery scans cannot trigger the retry. A stopped test, unresolved warning or failed verification still needs review.

## Check a session

**Overview** separates how long ago VRAM Live checked the reservation from the age of the most recent successful fresh follow-up. Both hold modes keep at most one overdue small check. After 20 seconds of quiet, the worker rechecks desktop activity, GPU load and memory headroom before trying the sample. A pending larger idle recheck gets priority and a successful 1 GiB sample clears the smaller request. A heat pause suspends sampling. A deferred check leaves the previous time alone.

**Faults by °C** in an original hold groups quick checks by core reading at completion, including those with zero extra faults. The graph excludes initial verification, full rechecks and incomplete probes. A temperature band with no checks has no measured rate. The report compares checks below 70 °C with those at or above it when both groups have samples. **Where extra faults appeared during monitoring** shows up to eight buffers with the most frequent unexpected errors across the whole session. Each buffer counts at most once per completed quick check. The trend chart separately shows up to 48 recent probes. Temperature and workload can rise together.

**Compare discovery scans** summarises matching discoveries in up to 24 recent local session folders and lists up to eight of them. The GPU model, test mode and tested amount must match. Interrupted discoveries are excluded. Keep the local folders for comparisons. ZIPs alone are insufficient.

The report aligns affected 1 MiB regions relative to the first failure, using the main group when identified in original mode. The alignment point always matches when both scans had errors. One failing region alone provides no spacing to compare. With multiple regions, check how many of the others appeared on at least two earlier dates. Several scans on one day count as a single date. A different first fault can shift the alignment. These counts cannot identify physical pages or distinguish two cards of the same model. They never affect the next selection.

**Discovery errors by core temperature** groups completed GPU sweeps in every mode by the latest GPU core reading. In the original 3090 Ti mode, **Discovery faults beyond the two expected patterns** shows up to eight buffers outside those windows that failed most often. The table needs a completed discovery and a recognisable main pattern, even if selection then failed. The offsets count allocations from the start of the main pattern. Multiple sweeps can share one reading. The mean includes error-free sweeps. Test patterns vary between sweeps, core and memory temperatures can differ, and these observations cannot establish a cause or a safe temperature. The original 3090 Ti quick checks use their own breakdown.

Choose **View report** for a local HTML snapshot. Refresh an already open report to see new snapshots. In **Scan only**, look for the amount tested, sweeps and mismatches.

For **Learn & hold**, compare **Selected memory** with **Affected buffers**. Open **Discovery errors by region** to see how often each region failed in each half. Under **Repeat checks**, look for missing matches or unexpected regions. A report records a moment in the session. Open **Overview** for the live status.

For a **default 3090 Ti hold**, use **Discovery summary** to compare the failing buffers with the usual selection. A chunk index reflects the order of allocations in one scan. A mismatch count can include repeated failures at the same location. For a completed pair, **Repeated margin errors** compares the extra 1 MiB regions seen at discovery with those that failed again under load and with the held buffers alone.

**Session history** shows peak temperature readings and, when present, the first, highest and last counts of unexpected regions inside the hold. **Temperature & faults** aligns temperatures with secondary and unexpected fault counts by probe. Probe durations and sweep counts vary. A correlation cannot prove that heat caused an error.

**Open results folder** opens `%LOCALAPPDATA%\VRAM-Live\Results`. Each session has a dated folder and a ZIP. Earlier versions keep their original report folders. The app writes a report during discovery, at full comparisons, when evidence changes, at idle checks and on normal exit. A blocked ZIP export retries at the next snapshot. Use the original folder while the archive is open. The tray and dashboard show the current status.

CSV files record scan chunks, error masks, held probes, temperature samples and verification results. External OCCT and game results are separate. The app does not upload logs. Reports can contain timestamps and diagnostic messages. Review them before sharing. Keep personal results out of version control.

For an independent comparison, wait until scanning has finished and review the status first. Record external test settings, duration, error count and tray status. If the hold is unverified or the main pattern has changed, stop external tests and inspect the report. A clean sample cannot cover every physical memory location.

## Game journal

Choose **Open game journal** in the tray to open a local page in your browser. Enter play time, crashes and visual glitches from sessions you’ve already played. Use one private label per game and settings. Separate entries by mode. Include short sessions that ended in a crash. Never disable a working hold or recreate a crash to collect evidence.

The journal compares events per 10 hours using total play time for each mode, filtered to the same GPU model, capacity and label. One crash in 30 minutes works out to 20 crashes per 10 hours. That small sample makes a poor prediction. Different drivers, settings or workloads can also change the result. The journal does not monitor games or feed data into testing.

The page lives at `%LOCALAPPDATA%\VRAM-Live\Results\Game-journal.html`. Entries use local storage in your browser profile, separate from reports and ZIPs. If storage is unavailable, export a private backup before closing the tab. Moving the page, switching browsers or clearing browser data may hide or remove entries. Under **Privacy & backups**, **Restore backup** replaces existing entries after confirmation. **Clear journal** removes entries in this browser. Delete exported backups separately.

For a compatibility summary, choose **View report → Game journal & compatibility** from an original local report. This supplies the GPU model, capacity, mode, result category and version. You can include workload totals without the label. Review the preview, copy the text and decide whether to share it. The GitHub form opens without the summary and identifies your account if you post. Keep backups, logs, reports and ZIPs private.

## Where to inspect the code

| Question | Source |
| --- | --- |
| What changes at Windows sign-in? | [Upgrade and sign-in rules](../internal/startup/startup.go), [Windows settings](../internal/startup/preferences_windows.go), [tray actions](../cmd/vram-live/main_windows.go) |
| How does the app verify a new version? | [Release checks](../internal/updater/feed.go), [executable replacement](../internal/updater/install.go) |
| Which device is opened? | [Windows CUDA and NVML calls](../internal/worker/device_windows.go) |
| How does the time estimate work? | [Progress and timing estimates](../cmd/vram-live/progress.go), [worker measurements](../internal/worker/telemetry.go) |
| What gets written and checked? | [Scan engine](../internal/worker/engine.go), [CUDA kernel](../internal/worker/gpu/mem.cu) |
| How does learning choose buffers? | [Selection and evidence checks](../internal/worker/learn.go), [live verification](../internal/worker/learning_session.go) |
| How does the report compare scans? | [Discovery evidence](../internal/worker/report_insights.go), [earlier scans](../internal/worker/session_comparison.go) |
| How does the journal handle private entries? | [Local page and report link](../internal/worker/journal.go), [storage and summary](../internal/worker/journal.js) |
| How does the default 3090 Ti hold choose buffers? | [Selection and evidence checks](../internal/worker/gate.go) |
| What if errors reappear? | [Fresh samples](../internal/worker/fresh.go), [worker](../internal/worker/worker.go), [replay tests](../internal/worker/replay_test.go) |
| What happens on sleep or restart? | [Supervisor](../cmd/vram-live/supervisor.go), [session management](../internal/worker/session.go), [dashboard after wake](../cmd/vram-live/wake.go) |
| How does heat recovery work? | [Temperature limits and cooldown](../internal/worker/temperature.go), [tray recovery](../cmd/vram-live/temperature.go), [Windows activity checks](../internal/desktop/activity_windows.go) |

## Build resources and related projects

The source includes `internal/worker/gpu/mem.cubin`. To regenerate it from `internal/worker/gpu/mem.cu`, run `python internal/worker/gpu/build.py` with CUDA 12.8 NVRTC available. The script also accepts a path to NVRTC. The kernel targets `sm_86`. To regenerate `cmd/vram-live/icon_windows_amd64.syso`, run `python scripts/branding/build.py` with Python 3 and Pillow 13.0.0. Different toolchains may change the checksums.

[VRAM Guard](https://github.com/Holozing1/vram-guard) and [GPU VRAM Quarantine](https://github.com/JoshBolding/gpu-vram-quarantine) explore related approaches. The Windows build includes the Go runtime. Its notice is in [GO-LICENSE.txt](../release/GO-LICENSE.txt).
