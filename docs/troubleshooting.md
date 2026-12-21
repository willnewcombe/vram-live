# Troubleshooting VRAM Live 3.6 beta

[Download and setup](../README.md#first-run) · [Status guide](status-guide.md) · [Upgrade](#how-do-i-upgrade) · [Remove the app](#how-do-i-uninstall)

**Stop the game or GPU test if you see visual glitches, a driver reset or an amber or red warning.** VRAM Live cannot stop other apps for you. Back up important data and avoid critical work on a card with known memory errors.

## How do I test VRAM for GPU artifacts or crashing games?

A broken texture, a flicker or a DirectX crash is a symptom. VRAM Live can answer a narrower question. **Did a buffer return the same values the test wrote?** It cannot identify the cause of a particular crash.

1. Save your work. Close games, OCCT, benchmarks and fullscreen apps. [Check your GPU and get the Windows ZIP](../README.md#will-it-work-on-my-pc).
2. Extract the ZIP. Open **VRAM-Live36.exe** and wait for the automatic test when the GPU is idle. Keep other GPU apps closed. Press **F1** for the status guide.
3. Open **View report**. Check the amount tested, how many sweeps finished and whether any values came back wrong. Keep the report private. If you need help, a short description of the result is enough.

**Scan only** runs once on eligible desktop RTX 30 and 40 series cards other than the 24 GB RTX 3090 Ti. It ends after one round of 68 sweeps. The 3090 Ti can continue into the [hold experiment](how-it-works.md#what-runs-automatically) if the first round finds a specific pattern.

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

A video memory test only needs to compare values. Picking which allocations to retain also needs evidence that the same errors recur in a recognisable group. The 2 GiB selection rules come from one 24 GB RTX 3090 Ti. Applying that layout to an unrelated GPU could leave the actual errors outside the hold. Even another 3090 Ti can fail in a different pattern.

**Scan only** ends with a report. It never shows a teal hold, reserves memory for gaming or keeps testing in the background. [Read the scan results guide](status-guide.md#scan-only).

## Can I play with a partial match?

**On the RTX 3090 Ti only, you can try cautiously when the icon is teal.** Keep VRAM Live running. The main error pattern repeated and the app has reserved the predicted second region. It could not confirm the second pattern. In 3.2 this was the amber “Second pattern uncertain” state.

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

VRAM Live normally reserves 128 buffers around a repeatable pattern. An extra failing buffer outside that range used to end the scan immediately. Since 3.5 the app can shift the range if the extra errors repeat or sit next to one that repeats, and all the evidence fits with room on both sides. The hold still uses 2 GiB. **Shifted hold** stays amber. Even if all the extra errors repeat inside those buffers, VRAM Live cannot tell where Windows will place a game's memory.

A red **No valid hold** means the app has no usable hold. Check the reason on **Overview**. If the selection failed, **Discovery summary** in the report can show which chunks failed and how far apart they were. Zero full checks is expected when the first round ends before verification. Chunk numbers only make sense within the same scan. [Selection rules](how-it-works.md#what-runs-automatically)

## Can I get a notification when the scan finishes?

The ready notification is for a 3090 Ti hold only. During that scan, right-click its tray icon and choose **Notify when ready**. This requests one silent notification when the hold turns teal. Windows may hide the notification. Left-click the tray icon to check the latest status. Amber or red means stop GPU work.

## How can I try the notification?

Right-click the tray icon and choose **Test silent notification in 10 seconds**. Switch to another window. The test uses the same silent Windows notification as alerts and leaves that window in focus. It never runs a GPU test. Windows can hide notifications, particularly in fullscreen mode. The preview is discarded if the PC sleeps or a real alert arrives first. Check **Controls** after a session for the last heat stop.

## What happens after a heat stop?

At **80 °C core** or **96 °C memory**, VRAM Live stops its GPU work and releases any hold. A memory reading of **N/A** means the app cannot monitor the memory temperature. Core monitoring still applies.

Scan only ends without automatic recovery. After an eligible heat stop during normal 3090 Ti monitoring, VRAM Live can try **one fresh scan**. Close games, OCCT and fullscreen apps, return to the desktop and leave the PC alone. The app waits for all these conditions to hold continuously for 60 seconds.

- GPU core at or below **65 °C**.
- Memory at or below **80 °C** when the sensor is available.
- GPU load below **25%** and at least **22,912 MiB** of VRAM free.
- No detected fullscreen activity in the foreground.

Windows must also report at least **60 seconds since the last user input** before the scan starts. Checking the dashboard with the mouse or keyboard can delay it. A busy or hot reading restarts the cooldown timer. Wait for both rounds of the new scan before trying a game. The old hold is gone.

**Pause** cancels recovery. A second heat stop gets no further automatic heat retry. Heat during a scan, a fresh allocation error or a lost sensor also needs review. Close GPU apps and inspect the report if one is available. Resolve the cause before trying another scan.

## Why is it stuck on “Waiting for an idle GPU”?

Close games, OCCT, benchmarks and other GPU apps. Exit fullscreen video or presentations and return to the desktop. In **Scan only**, check the free-memory requirement shown for your card. A 3090 Ti hold scan needs **four consecutive readings** with at least **22,912 MiB** free (shown as **22.38 GiB**), GPU load **below 25%** and no detected fullscreen activity. One busy reading restarts the count.

Fullscreen detection is a best effort. A windowed or background game can go unnoticed. Keep games closed once scanning begins. On the 3090 Ti, discovery and verification each have 68 sweeps, so the counter starts again at 1 for verification. Check overall progress and elapsed time on **Overview**.

## Why did a fresh memory error turn the icon red?

An error **inside** the hold occurred in a buffer already reserved by the app. A **fresh** error occurred in a separate allocation. That ends the session and releases the hold. Stop GPU work and check **Fresh memory** in the report. A skipped or deferred sample tested 0 MiB and gives no evidence about memory health.

## OCCT found VRAM errors on my RTX 3090 Ti. Can I block the bad memory?

VRAM Live looks for a pattern seen on one 24 GB RTX 3090 Ti. Windows and the driver can move the underlying memory. The app cannot disable a faulty chip, repair the card or guarantee that a game will avoid the fault.

Even another 3090 Ti may show **No baseline errors reproduced** or **No reproducible main cluster**. Both mean the app could not establish a hold. Neither rules out the errors OCCT found. Keep OCCT closed during scans and rechecks. Record its results separately, including the settings, duration, error count and tray status.

## Why does my DirectX game still glitch when the icon is teal?

Close the game. VRAM Live tests its own CUDA allocations. It cannot see which memory a DirectX game received. Even if every fresh sample came back clean, a game can still encounter corruption. Note the time and look at the session history in the report.

## What if I changed my graphics card?

A previous RTX 3090 Ti sign-in entry can still open the tray. On a card that supports Scan only, a sign-in launch skips the test. Right-click the tray icon and select **Turn off previous sign-in** if it appears. Start the next test manually when your games are closed.

## How do I upgrade?

1. Save your work and close games and GPU tests. Exit the old tray app. When upgrading on a 3090 Ti, leave **Start at Windows sign-in** alone.
2. [Download](https://github.com/willnewcombe/vram-live/releases/download/v3.6.0-beta.1/VRAM-Live36-windows-amd64.zip) and extract `VRAM-Live36-windows-amd64.zip` to a permanent local folder. Open `VRAM-Live36.exe` from there.
3. **Scan only** users can stop here. **RTX 3090 Ti** users should check **Controls → Start at Windows sign-in**. If startup was on, look for the message **Registered here. Windows can still disable it.** The app can update one recognised startup entry from 3.0 through 3.5 in place. Once the transfer succeeds, you can remove the old app folder. Your older reports stay in their original folders.

**Prefer to open it manually?** Switch off sign-in once in **Controls**. The app remembers Off from 3.4 onwards. Versions through 3.3 left no record of an Off choice, so automatic startup may turn on once during upgrade.

## Why didn't the app start at sign-in?

**Scan only** requires a manual launch. If you are replacing a 3090 Ti, turn off **Start at Windows sign-in** before swapping cards if possible. Scan only leaves older startup entries alone. Check **Windows Settings → Apps → Startup** to disable an old item if needed.

**Using a 3090 Ti?** First check the tray, including the hidden icons. Signing in starts the app quietly. A blue icon means it is waiting or scanning.

- **Check the switch in Controls.** If it is Off and you want automatic startup, turn it on. Read the message under the switch if it cannot be enabled. The message **On after the first GPU checks** means registration is still pending. If the GPU checks failed, review **Overview** before trying again.
- **Check the file.** Keep the original `VRAM-Live36.exe` name. Extract it to a short path on a fixed local drive. Run it from that folder. Temporary locations can prevent startup registration.
- **Check Windows Settings → Apps → Startup.** Windows can disable an item independently. The name may still include an older version number after an upgrade.
- **If there is a conflict**, VRAM Live leaves unrecognised or multiple entries alone. Keep the old folder until you have checked the message. Avoid deleting unfamiliar startup items. You can still run the app manually.

## How do I uninstall?

In **Scan only**, choose **Controls → Exit VRAM Live**. On the 3090 Ti, turn off **Controls → Start at Windows sign-in** and choose **Exit & release memory**. Then delete the extracted folder. The saved Off choice and your [local reports](#where-are-my-logs-and-what-should-i-share) remain on your PC.

## Does the hold survive sleep or closing the window?

Sleep ends the session. In **Scan only**, start another test manually if you need one. On the 3090 Ti, after a detected wake, the normal scan starts again once the GPU is idle. A manual pause survives sleep. Choose **Resume scan** to restart. Sleep or pause cancels the optional 60-minute check.

Closing the dashboard keeps the tray app running. To release an active hold, choose **Pause & release** on **Overview** or **Exit & release memory** under **Controls**.

## Where are my logs and what should I share?

Choose **Controls → Open results folder** or paste `%LOCALAPPDATA%\VRAM-Live\Results` into File Explorer. Open the dated folder and refresh `Report.html` for the latest snapshot. Check the dashboard for live status. Pre-3.4 reports stay in versioned folders such as `%LOCALAPPDATA%\VRAM-Live33\Results`.

VRAM Live does not upload logs. Review timestamps, diagnostic messages and any personal paths before sharing. Start with the exact warning and a short description of what you were doing. See [how to report a problem](../CONTRIBUTING.md).

[Setup and requirements](../README.md) · [How the checks work](./how-it-works.md)
