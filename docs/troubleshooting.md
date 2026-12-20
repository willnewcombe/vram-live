# Troubleshooting VRAM Live 3.2 beta

**Stop the game or GPU test if you see visual glitches, a driver reset or a red warning.** VRAM Live cannot stop other apps for you. Back up important data and avoid critical work on a card with known memory errors.

## OCCT found VRAM errors on my RTX 3090 Ti. Can I block the bad memory?

VRAM Live can keep 2 GiB of suspect memory allocated. This is called a **hold**. Windows and the driver can move the underlying memory. The app cannot disable a faulty chip, repair the card or guarantee that a game will avoid the fault.

The experiment looks for a pattern seen on one 24 GB RTX 3090 Ti. Even another 3090 Ti may show **No baseline errors reproduced** or **No reproducible main cluster**. Both mean the app could not establish a hold. Neither rules out the errors OCCT found.

Keep OCCT closed during scans and rechecks. Record its results separately, including the settings, duration, error count and tray status.

## Why does my DirectX game still glitch when the icon is teal?

Close the game. Teal means both patterns repeated and the fresh memory tested by VRAM Live passed that comparison. VRAM Live tests its own CUDA allocations. It cannot check the memory a DirectX game received or diagnose the cause of a crash.

Note when the glitch happened. Choose **Overview → View report** and look at the **Probe readings** under **Temperature & faults** for that time.

## Why is it stuck on “Waiting for an idle GPU”?

Check the blue message for free memory and GPU load. Close games, OCCT, benchmarks and other GPU apps. The scan starts automatically after **four consecutive readings** with at least **22,912 MiB** free (shown as **22.38 GiB**) and GPU load **below 25%**. One busy reading restarts the count.

Once scanning begins, keep those apps closed. The counter starts again at 1 for verification. Both stages have 68 sweeps.

## What does an amber hold mean?

Left-click the tray icon and read the heading on **Overview**.

| Dashboard heading | What to do |
| --- | --- |
| **Second pattern uncertain** | Review the report. The main pattern matched. The app keeps the predicted second region reserved even if it cannot confirm the fault there. |
| **New errors inside hold** | Stop external tests. Leave the app running and the GPU idle for the automatic recheck. |
| **Main pattern changed** | Stop GPU work and wait while the app checks whether the original errors still repeat. |

For **New errors inside hold**, the recheck needs 30 seconds below 25% GPU load with at least 18 GiB free. It tests 1 GiB of fresh memory and checks the held buffers again. **Even a clean recheck leaves this session unverified.** Choosing **Rescan when idle** releases the current hold immediately.

## Why did a fresh memory error turn the icon red?

An error **inside** the hold occurred in a buffer already reserved by the app. A **fresh** error occurred in a separate allocation. That ends the session and releases the hold. Stop GPU work and check **Fresh memory** in the report. A skipped or deferred sample tested 0 MiB and tells you nothing about memory health.

## How do I upgrade from 3.1?

1. Right-click the 3.1 tray icon. Untick **Start at Windows sign-in** if enabled, then choose **Exit and release memory**.
2. Save your work, close GPU apps and extract the 3.2 Windows ZIP to a permanent folder. Run `VRAM-Live32.exe`.
3. If you want automatic startup, enable **Controls → Start at Windows sign-in** in 3.2. The old version’s setting stays separate.

## Does the hold survive sleep or closing the window?

Sleep ends the session. After a detected wake, the normal scan starts again once the GPU is idle. A manual pause survives sleep. Choose **Resume scan** to restart. Sleep or pause cancels the optional 60-minute check.

Closing the dashboard keeps the tray app running. To free the memory, choose **Pause & release** on **Overview** or **Exit & release memory** under **Controls**.

## Where are my logs and what should I share?

Choose **Controls → Open results folder** or paste `%LOCALAPPDATA%\VRAM-Live32\Results` into File Explorer. Open the dated folder and refresh `Report.html` for the latest snapshot. Check the dashboard for live status.

VRAM Live does not upload logs. Review timestamps, diagnostic messages and any personal paths before sharing. Start with the exact warning and a short description of what you were doing. See [how to report a problem](../CONTRIBUTING.md).

[Setup and requirements](../README.md) · [How the checks work](./how-it-works.md)
