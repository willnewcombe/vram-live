# Troubleshooting VRAM Live 3.5 beta

[Download and setup](../README.md#first-run) · [Status guide](status-guide.md) · [Upgrade](#how-do-i-upgrade) · [Remove the app](#how-do-i-uninstall)

**Stop the game or GPU test if you see visual glitches, a driver reset or an amber or red warning.** VRAM Live cannot stop other apps for you. Back up important data and avoid critical work on a card with known memory errors.

## Can I play with a partial match?

**Yes, cautiously, if the icon is teal.** Keep VRAM Live running. The main error pattern repeated and the app has reserved the predicted second region. It could not confirm the second pattern. In 3.2 this was the amber “Second pattern uncertain” state.

Both teal states keep 2 GiB allocated. If you see **Both patterns matched**, the second pattern also repeated in a full check. Neither result guarantees a stable game. The extra 60-minute check is optional.

## Why did the hold disappear during a game?

Open **Overview**. If it shows **Hold released**, the app is cooling down with no active hold. If you see **No valid hold**, read the reason before starting another scan. A new blue scan or teal hold may already have replaced the previous session.

1. Check **Controls** for the last heat stop. It stays visible until you exit VRAM Live.
2. Choose **Controls → Open results folder** and open `Report.html` in the dated folder that covers your game. A fresh scan creates its own folder.
3. Check **Session history** for temperature peaks and the first, peak and last observations of unexpected regions. Check **Temperature & faults** for individual probes. Timing alone cannot establish the cause of a crash.

VRAM Live requests silent Windows notifications without bringing the dashboard forward. Windows may suppress them during a game. The app never pauses the game for you.

## What does amber mean?

Stop GPU work and read **Overview**.

| Dashboard heading | What to do |
| --- | --- |
| **Near temperature limit** | Let the card cool. The app warns at 78 °C core or 92 °C memory. |
| **Shifted hold** | The app selected a different range to include extra errors found in discovery. Check the report. This session stays unverified. |
| **New errors inside hold** | Leave the app running and the GPU idle for an automatic recheck. The memory stays reserved while the main pattern holds. |
| **Main pattern changed** | Wait while the app checks whether the original errors still repeat. |

For **New errors inside hold**, the recheck needs 30 seconds below 25% GPU load with at least 18 GiB free and no detected fullscreen activity. It tests 1 GiB of fresh memory and checks the held buffers again. **Even a clean recheck leaves this session unverified.** Choosing **Rescan when idle** releases the current hold immediately.

## Why did selection stop or move?

VRAM Live normally reserves 128 buffers around a repeatable pattern. An extra failing buffer outside that range used to end the scan immediately. In 3.5 the app can shift the range if the extra errors repeat or sit next to one that repeats, and all the evidence fits with room on both sides. The hold still uses 2 GiB. **Shifted hold** stays amber. Even if all the extra errors repeat inside those buffers, VRAM Live cannot tell where Windows will place a game's memory.

A red **No valid hold** means the app has no usable hold. Check the reason on **Overview**. If the selection failed, **Discovery summary** in the report can show which chunks failed and how far apart they were. Zero full checks is expected when the first round ends before verification. Chunk numbers only make sense within the same scan. [Selection rules](how-it-works.md#what-runs-automatically)

## Can I get a notification when the scan finishes?

While the app is scanning, right-click its tray icon and choose **Notify when ready**. This requests one silent notification when the hold turns teal. Windows may hide the notification. Left-click the tray icon to check the latest status. Amber or red means stop GPU work.

## How can I try the notification?

Right-click the tray icon and choose **Test silent notification in 10 seconds**. Switch to another window. The test uses the same silent Windows notification as alerts and leaves that window in focus. It never runs a GPU test. Windows can hide notifications, particularly in fullscreen mode. The preview is discarded if the PC sleeps or a real alert arrives first. Check **Controls** after a session for the last heat stop.

## What happens after a heat stop?

At **80 °C core** or **96 °C memory**, VRAM Live stops its GPU work and releases any hold. A memory reading of **N/A** means the app cannot monitor the memory temperature. Core monitoring still applies.

After an eligible heat stop during normal monitoring, VRAM Live can try **one fresh scan**. Close games, OCCT and fullscreen apps, return to the desktop and leave the PC alone. The app waits for all these conditions to hold continuously for 60 seconds.

- GPU core at or below **65 °C**.
- Memory at or below **80 °C** when the sensor is available.
- GPU load below **25%** and at least **22,912 MiB** of VRAM free.
- No detected fullscreen activity in the foreground.

Windows must also report at least **60 seconds since the last user input** before the scan starts. Checking the dashboard with the mouse or keyboard can delay it. A busy or hot reading restarts the cooldown timer. Wait for both rounds of the new scan before trying a game. The old hold is gone.

**Pause** cancels recovery. A second heat stop gets no further automatic heat retry. Heat during a scan, a fresh allocation error or a lost sensor also needs review. Close GPU apps and inspect the report if one is available. Resolve the cause before trying another scan.

## Why is it stuck on “Waiting for an idle GPU”?

Close games, OCCT, benchmarks and other GPU apps. Exit fullscreen video or presentations and return to the desktop. The normal scan needs **four consecutive readings** with at least **22,912 MiB** free (shown as **22.38 GiB**), GPU load **below 25%** and no detected fullscreen activity. One busy reading restarts the count.

Fullscreen detection is a best effort. A windowed or background game can go unnoticed. Keep games closed once scanning begins. Discovery and verification each have 68 sweeps, so the counter starts again at 1 for verification. Check overall progress and elapsed time on **Overview**.

## Why did a fresh memory error turn the icon red?

An error **inside** the hold occurred in a buffer already reserved by the app. A **fresh** error occurred in a separate allocation. That ends the session and releases the hold. Stop GPU work and check **Fresh memory** in the report. A skipped or deferred sample tested 0 MiB and gives no evidence about memory health.

## OCCT found VRAM errors on my RTX 3090 Ti. Can I block the bad memory?

VRAM Live looks for a pattern seen on one 24 GB RTX 3090 Ti. Windows and the driver can move the underlying memory. The app cannot disable a faulty chip, repair the card or guarantee that a game will avoid the fault.

Even another 3090 Ti may show **No baseline errors reproduced** or **No reproducible main cluster**. Both mean the app could not establish a hold. Neither rules out the errors OCCT found. Keep OCCT closed during scans and rechecks. Record its results separately, including the settings, duration, error count and tray status.

## Why does my DirectX game still glitch when the icon is teal?

Close the game. VRAM Live tests its own CUDA allocations. It cannot see which memory a DirectX game received. Even if every fresh sample came back clean, a game can still encounter corruption. Note the time and look at the session history in the report.

## How do I upgrade?

1. Save your work and close games and GPU tests. Right-click the old tray icon and choose **Exit and release memory**. **Leave Start at Windows sign-in alone.**
2. [Download](https://github.com/willnewcombe/vram-live/releases/download/v3.5.0-beta.1/VRAM-Live35-windows-amd64.zip) and extract `VRAM-Live35-windows-amd64.zip` to a permanent local folder. Open `VRAM-Live35.exe` from there.
3. Check **Controls → Start at Windows sign-in**. If startup was on, look for the message **Registered here. Windows can still disable it.** The app can update one recognised startup entry from 3.0 through 3.4 in place. Once the transfer succeeds, you can remove the old app folder. Your older reports stay in their original folders.

**Prefer to open it manually?** Switch off sign-in once in **Controls**. The app remembers Off from 3.4 onwards. Versions through 3.3 left no record of an Off choice, so automatic startup may turn on once during upgrade.

## Why didn't the app start at sign-in?

First check the tray, including the hidden icons. Signing in starts the app quietly. A blue icon means it is waiting or scanning.

- **Check the switch in Controls.** If it is Off and you want automatic startup, turn it on. Read the message under the switch if it cannot be enabled. The message **On after the first GPU checks** means registration is still pending. If the GPU checks failed, review **Overview** before trying again.
- **Check the file.** Keep the original `VRAM-Live35.exe` name. Extract it to a short path on a fixed local drive. Run it from that folder. Temporary locations can prevent startup registration.
- **Check Windows Settings → Apps → Startup.** Windows can disable an item independently. The name may still include an older version number after an upgrade.
- **If there is a conflict**, VRAM Live leaves unrecognised or multiple entries alone. Keep the old folder until you have checked the message. Avoid deleting unfamiliar startup items. You can still run the app manually.

## How do I uninstall?

Turn off **Controls → Start at Windows sign-in**, choose **Exit & release memory**, then delete the extracted folder. The saved Off choice and your [local reports](#where-are-my-logs-and-what-should-i-share) remain on your PC.

## Does the hold survive sleep or closing the window?

Sleep ends the session. After a detected wake, the normal scan starts again once the GPU is idle. A manual pause survives sleep. Choose **Resume scan** to restart. Sleep or pause cancels the optional 60-minute check.

Closing the dashboard keeps the tray app running. To free the memory, choose **Pause & release** on **Overview** or **Exit & release memory** under **Controls**.

## Where are my logs and what should I share?

Choose **Controls → Open results folder** or paste `%LOCALAPPDATA%\VRAM-Live\Results` into File Explorer. Open the dated folder and refresh `Report.html` for the latest snapshot. Check the dashboard for live status. Pre-3.4 reports stay in versioned folders such as `%LOCALAPPDATA%\VRAM-Live33\Results`.

VRAM Live does not upload logs. Review timestamps, diagnostic messages and any personal paths before sharing. Start with the exact warning and a short description of what you were doing. See [how to report a problem](../CONTRIBUTING.md).

[Setup and requirements](../README.md) · [How the checks work](./how-it-works.md)
