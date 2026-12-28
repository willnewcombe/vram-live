# Troubleshooting VRAM Live 3.13

[Download and setup](../README.md#first-run) · [Status guide](status-guide.md) · [Upgrade](#how-do-i-upgrade) · [Remove the app](#how-do-i-uninstall)

**Stop the game or GPU test if you see visual glitches, a driver reset or an amber or red warning.** VRAM Live cannot stop other apps for you. Back up important data and avoid critical work on a card with known memory errors.

## How do I test VRAM for GPU artifacts or crashing games?

A broken texture, a flicker or a DirectX crash is a symptom. VRAM Live can answer a narrower question. **Did a buffer return the same values the test wrote?** It cannot identify the cause of a particular crash.

1. Save your work. Close games, OCCT, benchmarks and fullscreen apps. [Check your GPU and get the Windows ZIP](../README.md#will-it-work-on-my-pc).
2. Extract the ZIP. Open **VRAM-Live.exe** and wait for the automatic test when the GPU is idle. Keep other GPU apps closed. Press **F1** for the status guide.
3. Open **View report**. Check the amount tested, how many sweeps finished and whether any values came back wrong. Keep the report private. If you need help, a short description of the result is enough.

On eligible desktop RTX 30 and 40 series cards other than the 24 GB RTX 3090 Ti, [Learn & hold](status-guide.md#learn-and-hold) starts automatically. A clean first round ends after 68 sweeps and releases all memory. If errors appear, the same run checks for a pattern it can hold. On the 3090 Ti the first round still looks for the [original pattern](how-it-works.md#what-runs-automatically).

## How can I run just one test?

On a supported card other than the 3090 Ti, use **Controls → Scan only** or the tray menu while learning. Switching releases any hold and pauses. Choose **Resume scan** for one round and a local report. Exiting and reopening VRAM Live restores automatic learning.

## What do the error counts mean?

| Result in Scan only | How to interpret it |
| --- | --- |
| **No errors observed** | The sampled buffers passed the patterns checked in this run. A different allocation, temperature or workload can give a different result. |
| **Errors detected** | At least one value came back wrong. Stop GPU work and avoid trusting this card with important data. If you use custom tuning, check whether the problem also occurs at manufacturer defaults. A repeatable failure is useful evidence for support or repair. |
| **Scan stopped** | The scan could not finish. Check the on-screen reason and any available report. A partial run cannot clear the card. |

One word can fail on multiple sweeps. **1,000 mismatches needn't mean 1,000 separate faulty locations.** A chunk number tells you when the test allocated that buffer within this run. It cannot locate a bad chip. A small clean run and a larger failed run cannot tell you how many gigabytes are safe to use.

## Why does OCCT find errors when VRAM Live finds none?

Two tests may receive different allocations, write different patterns or spend different lengths of time under load. An error in one test still matters. Compare the amount of VRAM tested, the settings and how long each test ran. Keep GPU tests separate. There is no need to recreate a crash to get help.

## Why can't I reserve faulty VRAM on my card?

[Check your GPU model](../README.md#will-it-work-on-my-pc). Most supported cards try automatically. A completed blue **No errors observed** result means that sample had no errors to hold. A previous OCCT failure still matters. A red **No valid hold** means the attempt failed. Check **View report** for the reason.

If you chose **Scan only**, the test always releases its memory. Close games and GPU tests before choosing **Controls → Learn & hold** or using the tray menu. This starts over with new allocations.

The option appears after **Errors detected** in a completed Scan only test. On the 24 GB RTX 3090 Ti, you can also choose it after the default scan finds errors it cannot fit to the original pattern, or while a **Partial match**, **Both patterns matched**, **Shifted hold** or **Expanded hold** is active. **Switching releases your current hold.** Keep a working hold if you want to continue that session.

If the scan was clean, interrupted or stopped by heat, or if errors appeared in fresh memory, read the report. The app cannot use these results to start learning. Avoid rescanning just to force a match.

## Why did learning stop?

Check **Overview** and **View report**. A red **No valid hold** means the workaround is off. Common causes include the following.

| Result | What happened |
| --- | --- |
| No repeatable errors | The new test may have received different memory. This cannot clear a previous error. |
| Inconsistent evidence | At least one area failed too rarely, only in one part of the scan or with a different pattern during verification. |
| Too little room or too many groups | The app could not include all failures plus neighbouring buffers within its limits. It refuses to leave an observed error out. |
| Fresh memory failed | Memory outside the hold returned bad data. Stop GPU work and review the result. |
| Pattern changed during play | The repeated checks could no longer confirm the same errors. Stop the game even if it still looks fine. |

The [matching rules](how-it-works.md#automatic-fault-pattern-learning) explain the repeat counts and memory budget. If you see repeated errors at manufacturer settings, check your warranty or ask a repair specialist. Keep important work off this GPU.

## Why did the size of my hold change?

The size depends on the current discovery sample and how spread out the errors are. On an RTX 4060, one affected buffer normally leads to a 272 MiB reservation, including the margin. Two separate groups can need more. VRAM Live uses at most a tenth of the tested sample, rounded down to 16 MiB buffers and capped at 2 GiB. If even one observed error or required neighbour would be left out, the attempt stops. The [sizing examples](how-it-works.md#what-counts-as-a-pattern) show how this works. The [original RTX 3090 Ti mode](#why-did-selection-stop-or-move) normally keeps 2 GiB and can expand to 2.5 GiB for a wider pattern.

## Will it remember the bad areas next time?

Windows and the driver can move the memory. A buffer number from a report is meaningful only during that scan. VRAM Live learns a new pattern each time. It never uses old reports to reserve memory.

**Rescan when idle** starts learning from scratch while you’re in Learn & hold. Switching to **Scan only** on other cards or **Return to default** on a 3090 Ti releases any hold and pauses. Choose **Resume scan** to start the selected mode. The next launch restores the card’s default.

## Can I play with a partial match?

**Partial match applies only to the default RTX 3090 Ti mode.** You can try cautiously when the icon is teal. Keep VRAM Live running. The main error pattern repeated and the app has reserved the predicted second region. It could not confirm the second pattern. In 3.2 this was the amber “Second pattern uncertain” state.

Both default 3090 Ti teal states keep 2 GiB allocated. If you see **Both patterns matched**, the second pattern also repeated in a full check. Neither result guarantees a stable game. The extra 60-minute check is optional.

## Why did the hold disappear during a game?

Open **Overview**. **[Heat pause](#what-is-a-heat-pause)** or **Heat recheck** means the memory is still reserved but unverified. If it shows **Hold released**, the app is cooling down with no active hold. If you see **No valid hold**, read the reason before starting another scan. A new blue scan or teal hold may already have replaced the previous session.

1. Read **Overview**. In the original 3090 Ti mode, check **Controls** for the last heat stop.
2. Choose **Controls → Open results folder** and open `Report.html` in the dated folder that covers your game. After a heat pause, compare **Heat pauses** with **Completed checks after cooling**. A fresh scan creates its own folder.
3. In Learn & hold, look for the last successful check and the reason for stopping. In the default 3090 Ti mode, check **Session history** for temperature peaks and the first, peak and last observations of unexpected regions. Check **Temperature & faults** for individual probes. Timing alone cannot establish the cause of a crash.

VRAM Live requests silent Windows notifications without bringing the dashboard forward. Windows may suppress them during a game. The app never pauses the game for you.

## What does amber mean?

Stop GPU work and read **Overview**. All modes can show a temperature warning. Both hold modes can pause to cool. The other amber headings apply to the original 3090 Ti mode.

| Dashboard heading | What to do |
| --- | --- |
| **Near temperature limit** | Let the card cool. The app warns at 78 °C core or 92 °C memory. |
| **Heat pause** or **Heat recheck** | Keep VRAM Live open and wait. The buffers stay reserved. [See the cooldown rules](#what-is-a-heat-pause). |
| **Shifted hold** | The app selected a different range to include extra errors found in discovery. Check the report. This session stays unverified. |
| **Expanded hold** | The same selection needed more than 2 GiB. Check the exact size in Overview. This session stays unverified. |
| **New errors inside hold** | Leave the app running and the GPU idle for an automatic recheck. The memory stays reserved while the main pattern holds. |
| **Main pattern changed** | Wait while the app checks whether the original errors still repeat. |

For **New errors inside hold**, the recheck needs 30 seconds below 25% GPU load with at least 18 GiB free and no detected fullscreen activity. It tests 1 GiB of fresh memory and checks the held buffers again. **Even a clean recheck leaves this session unverified.** Choosing **Rescan when idle** releases the current hold immediately.

## Why did selection stop or move?

The default 3090 Ti mode normally reserves 128 buffers (2 GiB). If an error outside that range repeats strongly or sits next to a strong failure, the app first tries moving the 128-buffer range. If that still needs more space, 3.13 can reserve the smallest range that fits, up to 160 buffers (2.5 GiB). The app decides once at discovery. It never adds memory while you play.

**Shifted hold** and **Expanded hold** stay amber. Keep games closed. Even when all extra faults repeat inside the selection and fresh memory passes, VRAM Live cannot tell where Windows will place game data.

A red **No valid hold** means the app has no usable hold. Check the reason on **Overview**. If the selection failed, **Discovery summary** in the report lists each outlying buffer, how far it was from the main group and how often it failed. A shift requires repeatable evidence or an immediately adjacent strong failure, and the whole span must fit with both margins. Zero full checks is expected when the first round ends before verification. Chunk numbers only make sense within the same scan. [Selection rules](how-it-works.md#what-runs-automatically)

**“Only 128 fit in 2 GiB”** was the old limit. Each buffer is 16 MiB. A shifted or expanded hold must cover every observed error, the predicted windows and four buffers on each side. A span of 121 buffers plus eight for the margins now uses 129 buffers (2,064 MiB). The span includes clean gaps. It does not measure the amount of damaged memory.

## Are errors more common when the GPU is warm?

Open **View report**. For the original 3090 Ti mode, compare the number of quick checks with extra errors against all checks at that temperature. The report also shows which offsets recur and separates discovery from monitoring. The 70 °C comparison is for reading the results only. It does not set a new heat limit. Core temperature, workload and test pattern can change together. Memory temperature may be unavailable. Never heat the GPU deliberately to collect readings.

## Can I get a notification when the scan finishes?

During Learn & hold or a default 3090 Ti hold scan, choose **Notify when ready** on **Overview** or in the tray. This requests one silent notification if the hold turns teal. Choose **Cancel notification** to turn it off. Windows may hide the notification. Left-click the tray icon to check the latest status. Amber or red means stop GPU work.

## How can I try the notification?

Right-click the tray icon and choose **Test silent notification in 10 seconds**. Switch to another window. The test uses the same silent Windows notification as alerts and leaves that window in focus. It never runs a GPU test. Windows can hide notifications, particularly in fullscreen mode. The preview is discarded if the PC sleeps or a real alert arrives first. In the original 3090 Ti mode, check **Controls** after a session for the last heat stop.

## What is a heat pause?

**Stop GPU work and leave VRAM Live open.** If the GPU core reaches 80 °C during an active hold, the app pauses memory tests. Both the default 3090 Ti hold and Learn & hold keep the suspect buffers reserved. The app continues reading temperatures. The amber status means the hold is unverified.

**Why is it still paused?** The core must stay at or below **75 °C** and memory below **92 °C** if available for **30 continuous seconds**. A warmer reading restarts the countdown. You can use the desktop while waiting.

**Heat recheck** automatically tests the same buffers again. Fresh memory samples still wait for an idle GPU. Wait for teal before trying a game. Earlier extra errors, including shifted and expanded holds, keep the session amber. A manual **Pause & release**, a rescan, sleep or exiting the tray app ends the reservation.

## What happens after a heat stop?

A heat stop releases the memory. During live monitoring, including a heat pause, the stop thresholds are **85 °C core** or **96 °C memory**. Scan only, discovery, initial verification and the 60-minute check still stop at **80 °C core** or **96 °C memory**. A memory reading of **N/A** means the app cannot monitor the memory temperature. Core monitoring still applies.

Scan only and Learn & hold stop without automatic recovery. After an eligible heat stop during default 3090 Ti monitoring, VRAM Live can try **one fresh scan**. Close games, OCCT and fullscreen apps, return to the desktop and leave the PC alone. The app waits for all these conditions to hold continuously for 60 seconds.

- GPU core at or below **65 °C**.
- Memory at or below **80 °C** when the sensor is available.
- GPU load below **25%** and at least **22,912 MiB** of VRAM free.
- No detected fullscreen activity in the foreground.

Windows must also report at least **60 seconds since the last user input** before the scan starts. Checking the dashboard with the mouse or keyboard can delay it. A busy or hot reading restarts the cooldown timer. Wait for both rounds of the new scan before trying a game. The old hold is gone.

**Pause** cancels recovery. A second heat stop gets no further automatic heat retry. Heat during a scan, a fresh allocation error or a lost sensor also needs review. Close GPU apps and inspect the report if one is available. Resolve the cause before trying another scan.

## Why is it stuck on “Waiting for an idle GPU”?

Close games, OCCT, benchmarks and other GPU apps. Exit fullscreen video or presentations and return to the desktop. In **Scan only** and **Learn & hold**, check the free-memory requirement shown for your card. A default 3090 Ti hold scan needs **four consecutive readings** with at least **22,912 MiB** free (about **22.38 GiB**), GPU load **below 25%** and no detected fullscreen activity. One busy reading restarts the count.

**Overview** distinguishes high GPU use, low free VRAM and a desktop that’s still unavailable. **GPU is busy** means you already have enough free memory. **More VRAM needed** shows how many MiB to free. **GPU and VRAM busy** means both need attention.

The four marks count quiet readings before the scan. VRAM Live checks immediately, then every two seconds. With no interruptions that takes about six seconds. A windowed or background game can go unnoticed. Keep games closed once scanning begins.

## Why did the scan restart?

An automatic scan on the 24 GB RTX 3090 Ti can retry once if Windows reports desktop activity. A presentation, a fullscreen window, a brief focus change or an unavailable desktop can trigger the guard. The report shows the start trigger. The app releases its allocations and waits for four quiet readings before starting a fresh scan. Choose **Pause** to cancel. A second interruption stops it. This retry never applies to a manual scan, Learn & hold, Scan only, heat recovery or a failed memory test.

## How long until I can play?

**Overview → Overall progress** covers the whole scan. **Scan only** runs one round of 68 sweeps. An automatic learning scan can also finish after one round if the sample is clean. A successful hold scan has three steps on one bar. It looks for errors, tests fresh memory alongside any suspect buffers, then checks those buffers on their own. The separate 60-minute check on the 3090 Ti is optional.

**Time to result** uses the median of up to five comparable scans across launches. After sleep, it adds the remaining wake delay and the time to finish four quiet readings. For example, if the typical scan took 2 min 11 s, the initial estimate is about 2 min 30 s with a 12-second delay and six seconds of checks. A busy GPU, low memory or an unavailable desktop can extend the wait. The estimate disappears while a check is blocked.

**Estimating time** is normal until the first long check finishes. VRAM Live uses this scan’s progress and can reuse timings from a completed scan with the same GPU model, memory size and mode. Different steps take different amounts of time, so the estimate can change. To reset saved estimates, exit the tray app and delete only `%LOCALAPPDATA%\VRAM-Live\scan-timings.json`.

For either hold mode, **wait for teal**. Choose **Notify when ready** on **Overview** and check the [result](status-guide.md) before playing, even if the estimate has run out.

## Why did a fresh memory error turn the icon red?

An error **inside** the hold occurred in a buffer already reserved by the app. A **fresh** error occurred in a separate allocation. That ends the session and releases the hold. Stop GPU work and check **Fresh memory** in the report. A skipped or deferred sample tested 0 MiB and gives no evidence about memory health.

## OCCT found VRAM errors on my RTX 3090 Ti. Can I block the bad memory?

The default scan looks for a pattern seen on one 24 GB RTX 3090 Ti. **Learn & hold** can look for a different pattern on your card. Windows and the driver can move the underlying memory. The app cannot disable a faulty chip, repair the card or guarantee that a game will avoid the fault.

Even another 3090 Ti may show **No baseline errors reproduced** or **No reproducible main cluster**. Both mean the app could not establish a hold. Neither rules out the errors OCCT found. Keep OCCT closed during scans and rechecks. Record its results separately, including the settings, duration, error count and tray status.

## Why does my DirectX game still glitch when the icon is teal?

Close the game. VRAM Live tests its own CUDA allocations. It cannot see which memory a DirectX game received. Even if every fresh sample came back clean, a game can still encounter corruption. Note the time and compare it with **Repeat checks** in a learning report or **Session history** in a default 3090 Ti report.

## What if I changed my graphics card?

A previous RTX 3090 Ti sign-in entry can still open the tray. On a card that supports Scan only, a sign-in launch skips the test. Right-click the tray icon and select **Turn off previous sign-in** if it appears. Start the next test manually when your games are closed.

## How do I upgrade?

**On 3.8 or later?** Open **Updates → Check now → Download for next launch**, or switch on **Automatic updates**. When **Ready for next launch** appears, finish playing and close games and other GPU tests. Automatic downloads never force a restart.

| Installed version | What to do when ready |
| --- | --- |
| **3.8 or 3.9** | Right-click the tray icon and exit to install. Reopen the same `VRAM-Live.exe` once. **X** only hides the dashboard. |
| **3.10 or later** | Choose **Update and restart** to install now and reopen VRAM Live in place. To install later, leave the update queued until you exit. |

Restarting stops any test and releases the current hold. Windows keeps running. Versions 3.8 to 3.11 update to 3.12 first. Choose **Check now** again after restarting to get 3.13. Check **Updates → Installed** for `v3.13.0`. A fresh scan starts in your card’s default mode when the GPU is idle. Only on a 3090 Ti do you need to choose **Learn & hold** again after an eligible result.

**On 3.7 or earlier?** Install the new version manually once. You can also use these steps if an update fails. Check the download against the 3.13 checksums.

1. Save your work and close games and GPU tests. Exit the old tray app. When upgrading on a 3090 Ti, leave **Start at Windows sign-in** alone.
2. [Download](https://github.com/willnewcombe/vram-live/releases/download/v3.13.0/VRAM-Live313-windows-amd64.zip) and [check](../README.md#check-the-download) `VRAM-Live313-windows-amd64.zip`. Extract it to a new, permanent local folder you can write to. Open `VRAM-Live.exe` there as your usual Windows user. Update any desktop shortcut to point to that file.
3. **RTX 3090 Ti** users should check **Controls → Start at Windows sign-in**. If startup was on, look for the message **Registered here. Windows can still disable it.** The app can update one recognised startup entry in place. Once the transfer succeeds, you can remove the old app folder. Your older reports stay in their original folders.
4. **All cards** · Open **Updates**. Automatic updates start Off unless you previously switched them on. Your choice here is independent of Windows sign-in.

**Prefer to open it manually?** Switch off sign-in once in **Controls**. The app remembers Off from 3.4 onwards. Versions through 3.3 left no record of an Off choice, so automatic startup may turn on once during upgrade.

## How do I cancel an update?

Open **Updates** before exiting or choosing **Update and restart**. Turn **Automatic updates** off to cancel an automatic download or queued update. For a manual download that shows **Ready for next launch**, choose **Cancel update**. Your scan or hold can continue.

## Why didn't my update install?

- **No restart button?** It appears from 3.10 once a download is ready. In 3.8 or 3.9, [exit and reopen once](#how-do-i-upgrade).
- **Restart unavailable?** Close games and exit fullscreen before trying again. VRAM Live checks the foreground app and can miss a running game.
- **Restart cancelled or install failed?** Check **Overview**. If the app is paused, try the update again or choose **Resume scan**. The previous hold has ended.
- **Still on the previous version?** Check **Updates → Installed** in the same folder. If Windows blocks the new version from opening, the updater tries to restore the old copy. After an interrupted shutdown, the app may need an internet connection to verify and download the update again.
- **Check or download failed?** A new release can take time to appear everywhere on GitHub. Try **Check now** later. If the published checksums disagree, leave that download alone. [How the app verifies updates](how-it-works.md#how-updates-work).
- **Updates unavailable?** Use the original `VRAM-Live.exe` name in a short, writable folder on a fixed local NTFS drive. Avoid temporary, shared, synced or linked folders. Open the app as a regular user. Leave Windows security settings in place.
- **Need to recover?** Look beside the app for a backup such as `VRAM-Live.previous-v3.8.0-beta.1.bak`. The version in the name is the one it replaced. The simplest way to go back is to [download the earlier release](https://github.com/willnewcombe/vram-live/releases), verify its ZIP against that release's checksums and extract it into a separate folder. Turn off automatic updates before switching back if you can.

Updates replace only the executable. `START-HERE.txt` and `SHA256SUMS.txt` in the extracted folder still refer to the original ZIP. To check an updated executable, run `Get-FileHash -Algorithm SHA256 .\VRAM-Live.exe` in PowerShell in that folder. Compare the hash with the executable entry in the **SHA256SUMS.txt** attached to the [release](https://github.com/willnewcombe/vram-live/releases) matching **Updates → Installed**.

## Why didn't the app start at sign-in?

On supported cards other than the RTX 3090 Ti, open VRAM Live yourself. Automatic learning starts once the app opens and the GPU is quiet. If you are replacing a 3090 Ti, turn off **Start at Windows sign-in** before swapping cards if possible. Scan only leaves older startup entries alone. Check **Windows Settings → Apps → Startup** to disable an old item if needed.

**Using a 3090 Ti?** First check the tray, including the hidden icons. Signing in starts the app quietly. A blue icon means it is waiting or scanning.

- **Check the switch in Controls.** If it is Off and you want automatic startup, turn it on. Read the message under the switch if it cannot be enabled. The message **On after the first GPU checks** means registration is still pending. If the GPU checks failed, review **Overview** before trying again.
- **Check the file.** Keep the original `VRAM-Live.exe` name. Extract it to a short path on a fixed local drive. Run it from that folder. Temporary locations can prevent startup registration.
- **Check Windows Settings → Apps → Startup.** Windows can disable an item independently. The name may still include an older version number after an upgrade.
- **If there is a conflict**, VRAM Live leaves unrecognised or multiple entries alone. Keep the old folder until you have checked the message. Avoid deleting unfamiliar startup items. You can still run the app manually.

## How do I uninstall?

Open **Updates** and [cancel any pending update](#how-do-i-cancel-an-update). Leave **Automatic updates** off.

On a 3090 Ti, choose **Controls → Return to default** if you were learning, then turn off **Start at Windows sign-in**. On any card, use **Exit & release memory** or **Exit VRAM Live**. Delete the extracted folder. Your startup preference and [local reports](#where-are-my-logs-and-what-should-i-share) remain on your PC. To remove journal entries, open the journal and choose **Privacy & backups → Clear journal**. Delete private backup files separately.

## Does the hold survive sleep or closing the window?

Sleep ends the session. In **Scan only**, start another test manually if you need one. After a detected wake, the default 3090 Ti hold starts over when the GPU is idle. An active learned hold starts learning from scratch when idle. A manually paused, failed or interrupted learning attempt needs a manual restart. A manual pause survives sleep. Choose **Resume scan** to restart. Sleep or pause cancels the optional 60-minute check.

**Waking up** gives the GPU 12 seconds to settle before the app checks for an idle GPU. For an automatic rescan, **Overview** can open once without taking focus. The app waits while the desktop is locked or it detects a game or fullscreen app. If you dismiss the dashboard, it stays hidden for that rescan. Click the tray icon to check manually.

**Prefer a quiet desktop?** Turn off **Controls → Show dashboard after wake**. This setting starts On. Turning it off keeps the dashboard hidden while automatic rescans continue. It leaves your sign-in and update choices alone. If the app cannot read or save this preference, the dashboard stays closed on wake for that session.

Closing the dashboard keeps the tray app running. To release an active hold, choose **Pause & release** on **Overview** or **Exit & release memory** under **Controls**.

## Where did my game journal go?

Choose **Open game journal** in the tray. The journal uses this browser profile on this PC. Try the original browser, profile and local page location. Private browsing, blocked storage or clearing browser data can remove entries. If the journal warns that entries are temporary, export a private backup before closing the tab. Restoring a backup replaces the entries in the current browser after confirmation. [How comparisons and backups work](how-it-works.md#game-journal)

## Where are my logs and what should I share?

Choose **Controls → Open results folder** or paste `%LOCALAPPDATA%\VRAM-Live\Results` into File Explorer. Open the dated folder and refresh `Report.html` for the latest snapshot. Check the dashboard for live status. Pre-3.4 reports stay in versioned folders such as `%LOCALAPPDATA%\VRAM-Live33\Results`.

Choose **View report → Game journal & compatibility** to prepare a short summary. Use the original local report because the journal page lives outside the session ZIP. Review the text before copying it. Submitting an issue on GitHub is public. Keep raw reports, logs, ZIPs and journal backups private. Start with the exact warning and a short description of what you were doing. See [how to report a problem](../CONTRIBUTING.md).

[Setup and requirements](../README.md) · [How the checks work](./how-it-works.md)
