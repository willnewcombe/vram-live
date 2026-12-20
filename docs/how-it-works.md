# How VRAM Live tests GPU memory

[First run](../README.md) · [Troubleshooting](troubleshooting.md) · [Build and test](../CONTRIBUTING.md)

VRAM Live tests buffers that it allocates through CUDA. It compares the values read back against what it wrote. When the pattern matches, it keeps a group of buffers allocated for this session, then checks what happens in newly allocated memory. The experiment came from observations on one RTX 3090 Ti.

**A buffer index is an allocation number.** It cannot tell you a chip number or physical page address. The Windows GPU memory manager and driver can change the physical backing of an allocation. Even when the app finds the same error twice, it cannot fence off that address for a game. A failed match or a clean sample cannot rule out faulty hardware.

## Reading the dashboard

The map shows the 128 selected buffers in allocation order. Hover to see a buffer number and its role. Each tile represents 16 MiB. **Main**, **Second** and **Extra** mark observed errors. **Reserve** marks the other selected buffers. A tile can contain more than one faulty 1 MiB region. A buffer number is meaningful only within its session. The map keeps earlier observations, even when a later probe is quiet.

**Controls** shows the most recent main and secondary counts and the highest number of unexpected 1 MiB regions seen together. The short graph beside GPU core shows recent readings. A missing memory temperature sensor displays as N/A. Use Tab, Shift+Tab, Enter or Space for keyboard controls and the left and right arrows to switch tabs.

## What runs automatically

- **Discovery** combines four CPU passes and 64 GPU sweeps. It uses up to 85% of reported VRAM and budgets at least 2 GiB of spare space during allocation. The main pattern needs at least three strongly failing buffers within a 13-buffer window.
- **Selection** keeps 128 buffers of 16 MiB, from 28 before the first strong match through 99 after it. The secondary prediction covers positions 53 to 56 after that match. Driver and application overhead is additional. An observed discovery error outside the proposed selection rejects the plan.
- **Verification** checks a large fresh set alongside the selected buffers, then probes the selection on its own. The main pattern must recur in every original main buffer and match at least 75% of its failing 1 MiB regions. Confirming the second pattern requires a shared failing region in both full probes.
- **Monitoring** starts a held probe after about 30 seconds, then normally every minute. A weak result gets another check sooner. The worker tries an extra 256 MiB fresh sample every five minutes when idle. Held probes can affect performance during a game.
- **New errors inside the hold** trigger a distinct warning. After 30 seconds of low load with at least 18 GiB free, the worker samples 1 GiB of fresh memory with eight sweeps, then runs 64 sweeps on the retained buffers. It keeps the warning even if the recheck passes. Up to three attempts are allowed, at least five minutes apart, with one completed automatic recheck per session.
- **Errors outside the hold** in a fresh allocation end the session. Invalid evidence, lost monitoring and temperature limits also invalidate it. A lost main pattern or monitoring gap can trigger one automatic retry when idle. A hard failure needs a deliberate rescan or a new wake cycle.
- **Temperature limits** stop the worker at 80 °C GPU core or 96 °C memory if that sensor is available. Losing a previously available memory sensor also stops it. VRAM Live cannot stop games or other applications. Missing memory readings leave a gap in monitoring.
- **Sleep** invalidates the previous assessment. After a detected wake the app waits briefly, then repeats the normal scan when idle. Check the dashboard after wake. Windows sign-in startup is optional, off by default, and runs in the tray.

**Rescan when idle** releases the current hold immediately and waits to create a new one. **Pause & release** cancels any test. **Run 60-minute check** asks once before repeating full comparisons on the same hold. Close games and other tests first and stay nearby. It may finish after the hour as the last comparison completes. Pause or sleep cancels it.

## Check a session

Choose **View report** for a local HTML snapshot. Refresh an already open report to see new snapshots. The chart aligns temperatures with secondary and unexpected fault counts by probe. Probe durations and sweep counts vary. The chart cannot prove a temperature cause.

**Open results folder** opens `%LOCALAPPDATA%\VRAM-Live32\Results`. Each session has a dated folder and a ZIP. The app writes a report during discovery, at full comparisons, when evidence changes, at idle checks and on normal exit. A blocked ZIP export retries at the next snapshot. Use the original folder while the archive is open. The report is a snapshot. The tray and dashboard show the current status.

CSV files record scan chunks, error masks, held probes, temperature samples and verification results. External OCCT and game results are separate. The app does not upload logs. Reports can contain timestamps and diagnostic messages. Review them before sharing. Keep personal results out of version control.

For an independent comparison, wait until scanning has finished and review the status first. Record external test settings, duration, error count and tray status. If the hold is unverified or the main pattern has changed, stop external tests and inspect the report. A clean sample cannot cover every physical memory location.

## Where to inspect the code

| Question | Source |
| --- | --- |
| Which device is opened? | [Windows CUDA and NVML calls](../device_windows.go) |
| What gets written and checked? | [Scan engine](../engine.go), [CUDA kernel](../gpu/mem.cu) |
| Which buffers stay allocated? | [Selection and evidence checks](../gate.go) |
| What if errors reappear? | [Fresh samples](../fresh.go), [worker](../worker.go), [replay tests](../replay_test.go) |
| What happens on sleep or restart? | [Supervisor](../supervisor.go), [session management](../session.go) |

## Build resources and related projects

The source includes `gpu/mem.cubin`. To regenerate it from `gpu/mem.cu`, run `python gpu/build.py` with CUDA 12.8 NVRTC available. The script also accepts a path to NVRTC. The kernel targets `sm_86`. To regenerate `icon_windows_amd64.syso`, run `python branding/build.py` with Python 3 and Pillow 13.0.0. Different toolchains may change the checksums.

[VRAM Guard](https://github.com/Holozing1/vram-guard) and [GPU VRAM Quarantine](https://github.com/JoshBolding/gpu-vram-quarantine) explore related approaches. The Windows build includes the Go runtime. Its notice is in [GO-LICENSE.txt](../GO-LICENSE.txt).
