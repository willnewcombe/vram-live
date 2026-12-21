# How VRAM Live tests GPU memory

[First run](../README.md#first-run) · [Status guide](status-guide.md) · [Troubleshooting](troubleshooting.md) · [Build and test](../CONTRIBUTING.md)

VRAM Live tests buffers that it allocates through CUDA. It compares the values read back against what it wrote. When the pattern matches, it keeps a group of buffers allocated for this session, then checks what happens in newly allocated memory. The experiment came from observations on one RTX 3090 Ti.

**A buffer index is an allocation number.** It cannot tell you a chip number or physical page address. The Windows GPU memory manager and driver can change the physical backing of an allocation. Even when the app finds the same error twice, it cannot fence off that address for a game. A failed match or a clean sample cannot rule out faulty hardware.

## Sign-in and upgrades

Open the extracted executable manually from a permanent local folder. The app checks GPU compatibility and sensor readings before setting up automatic startup. At sign-in, VRAM Live starts in the tray and waits for a quiet GPU. It still needs to find and verify a fresh hold.

VRAM Live records the sign-in choice under `HKEY_CURRENT_USER\Software\VRAMLive`. Its startup command uses the current user's `Software\Microsoft\Windows\CurrentVersion\Run` key. On upgrade, the app can update one recognised older command to point to the new executable. Keeping the entry name lets Windows retain its own startup setting. The app leaves ambiguous or unfamiliar entries alone. If a previously managed entry is removed elsewhere, the app waits for you to switch it on again. See [startup troubleshooting](troubleshooting.md#why-didnt-the-app-start-at-sign-in).

An Off choice made in 3.4 or later persists across upgrades. Earlier versions left no record of turning startup off, so the new default can apply once. The app runs from the extracted folder. It does not install another copy or fetch an update.

## Reading the dashboard

During a normal scan, **Overview** shows elapsed time and overall progress. The two bars track discovery and verification. The overall count covers 136 sweeps. The counter in the ring starts again for the verification round. Individual sweeps take different amounts of time. Right-click the tray icon and choose **Notify when ready** for a single silent notification if the scan reaches an active teal hold. Check the dashboard before launching a game, as the state can change.

The map shows the 128 selected buffers in allocation order. Hover to see a buffer number and its role. Each tile represents 16 MiB. **Main**, **Second** and **Extra** mark observed errors. **Reserve** marks the other selected buffers. A tile can contain more than one faulty 1 MiB region. A buffer number is meaningful only within its session. The map keeps earlier observations, even when a later probe is quiet.

**Controls** shows the most recent main and secondary counts and the highest number of unexpected 1 MiB regions seen together. The short graph beside GPU core shows recent readings. A missing memory temperature sensor displays as N/A. Use Tab, Shift+Tab, Enter or Space for keyboard controls and the left and right arrows to switch tabs. Press F1 for the status guide.

**Teal** means a hold is active and you can try gaming cautiously. A **Partial match** keeps the second region reserved without confirming the second pattern. **Both patterns matched** means the second pattern repeated during a full comparison. Either result can change during play. Stop on any glitch, driver reset or amber or red warning.

## What runs automatically

- **Discovery** combines four CPU passes and 64 GPU sweeps. It uses up to 85% of reported VRAM and budgets at least 2 GiB of spare space during allocation. The main pattern needs at least three strongly failing buffers within a 13-buffer window.
- **Selection** normally keeps 128 consecutive 16 MiB buffers, from 28 before the first strong match through 99 after it. The secondary prediction covers positions 53 to 56 after that match. The selected buffers total 2 GiB, plus driver and application overhead.
- **Shifted hold** is a diagnostic fallback for errors beyond that usual range. Each outlying buffer must show a strong failure or sit immediately next to one that does. A strong failure requires at least 16 sweeps with errors and 32 incorrect words in total. The new range must cover every observed discovery error and both predicted windows, with at least four spare buffers on either side. If the evidence is too spread out or an isolated error fails these rules, selection stops. The app never increases its hold beyond 128 buffers. A shifted hold remains amber even if the extra errors disappear during verification.
- **Verification** checks a large fresh set alongside the selected buffers, then probes the selection on its own. The main pattern must recur in every original main buffer and match at least 75% of its failing 1 MiB regions. Confirming the second pattern requires a shared failing region in both full probes.
- **Monitoring** starts a held probe after about 30 seconds, then normally every minute. A weak result gets another check sooner. The worker tries an extra 256 MiB fresh sample every five minutes when idle. Held probes can affect performance during a game.
- **New errors inside the hold** trigger an amber warning. After 30 seconds below 25% GPU load with at least 18 GiB free and no detected fullscreen activity, the worker samples 1 GiB of fresh memory with eight sweeps, then runs 64 sweeps on the retained buffers. It keeps the warning even if the recheck passes. Up to three attempts are allowed, at least five minutes apart, with one completed automatic recheck per session.
- **Errors outside the hold** in a fresh allocation end the session. Invalid evidence, lost monitoring and temperature limits also invalidate it. A lost main pattern or monitoring gap can trigger one automatic retry when idle. A hard failure needs a deliberate rescan or a new wake cycle.
- **Sleep** invalidates the previous assessment. After a detected wake the app waits briefly, then repeats the normal scan when idle. Check the dashboard after wake.

**Rescan when idle** releases the current hold immediately and waits to create a new one. **Pause & release** cancels any test. **Run 60-minute check** asks once before repeating full comparisons on the same hold. Close games and other tests first and stay nearby. It may finish after the hour as the last comparison completes. Pause or sleep cancels it.

## Heat warnings and recovery

| Sensor | Warn | Stop and release | Cool enough to retry |
| --- | --- | --- | --- |
| GPU core | 78 °C | 80 °C | 65 °C or lower |
| Memory, when available | 92 °C | 96 °C | 80 °C or lower |

VRAM Live requests silent Windows tray notifications for heat warnings and releases. Windows may suppress them. Automatic alerts leave the foreground window alone. VRAM Live cannot stop other apps or guarantee a warning before temperatures reach a cutoff. **Controls** keeps the last heat stop visible until the app exits.

During normal monitoring a heat stop can start [one cooldown and fresh scan](troubleshooting.md#what-happens-after-a-heat-stop). The previous worker exits and releases its allocations. The replacement waits for 60 seconds of cool readings with at least 22,912 MiB free, less than 25% GPU load and no detected fullscreen activity. Starting the scan also requires 60 seconds without user input. The new session rediscovers the pattern from scratch.

Pause cancels recovery. A second heat stop cannot keep the app in a retry loop. Heat during discovery, verification or an extended test, fresh allocation errors and sensor failures do not trigger this recovery. A memory sensor that was never available leaves a gap in monitoring. Losing a previously available reading stops the check.

## How the app checks for games

The Windows worker checks the shell's activity state and the foreground window's size locally. It defers scans and fresh samples when it detects fullscreen activity. For heat recovery it also asks Windows how long it has been since the last input. These checks use no game or keyboard hooks and record no keystrokes or window titles. A windowed or background game can escape detection. A fullscreen video or presentation can also delay a scan. Keep GPU apps closed during scans.

## Check a session

Choose **View report** for a local HTML snapshot. Refresh an already open report to see new snapshots. Use **Discovery summary** to compare the failing buffers with the usual selection. A chunk index reflects the order of allocations in one scan. A mismatch count can include repeated failures at the same location. For a completed pair, **Repeated margin errors** compares the extra 1 MiB regions seen at discovery with those that failed again under load and with the held buffers alone.

**Session history** shows peak temperature readings and, when present, the first, highest and last counts of unexpected regions inside the hold. **Temperature & faults** aligns temperatures with secondary and unexpected fault counts by probe. Probe durations and sweep counts vary. A correlation cannot prove that heat caused an error.

**Open results folder** opens `%LOCALAPPDATA%\VRAM-Live\Results`. Each session has a dated folder and a ZIP. Earlier versions keep their original report folders. The app writes a report during discovery, at full comparisons, when evidence changes, at idle checks and on normal exit. A blocked ZIP export retries at the next snapshot. Use the original folder while the archive is open. The tray and dashboard show the current status.

CSV files record scan chunks, error masks, held probes, temperature samples and verification results. External OCCT and game results are separate. The app does not upload logs. Reports can contain timestamps and diagnostic messages. Review them before sharing. Keep personal results out of version control.

For an independent comparison, wait until scanning has finished and review the status first. Record external test settings, duration, error count and tray status. If the hold is unverified or the main pattern has changed, stop external tests and inspect the report. A clean sample cannot cover every physical memory location.

## Where to inspect the code

| Question | Source |
| --- | --- |
| What changes at Windows sign-in? | [Upgrade and sign-in rules](../startup.go), [Windows settings](../preferences_windows.go), [tray actions](../application_windows.go) |
| Which device is opened? | [Windows CUDA and NVML calls](../device_windows.go) |
| What gets written and checked? | [Scan engine](../engine.go), [CUDA kernel](../gpu/mem.cu) |
| Which buffers stay allocated? | [Selection and evidence checks](../gate.go) |
| What if errors reappear? | [Fresh samples](../fresh.go), [worker](../worker.go), [replay tests](../replay_test.go) |
| What happens on sleep or restart? | [Supervisor](../supervisor.go), [session management](../session.go) |
| How does heat recovery work? | [Temperature limits and cooldown](../temperature.go), [Windows activity checks](../activity_windows.go) |

## Build resources and related projects

The source includes `gpu/mem.cubin`. To regenerate it from `gpu/mem.cu`, run `python gpu/build.py` with CUDA 12.8 NVRTC available. The script also accepts a path to NVRTC. The kernel targets `sm_86`. To regenerate `icon_windows_amd64.syso`, run `python branding/build.py` with Python 3 and Pillow 13.0.0. Different toolchains may change the checksums.

[VRAM Guard](https://github.com/Holozing1/vram-guard) and [GPU VRAM Quarantine](https://github.com/JoshBolding/gpu-vram-quarantine) explore related approaches. The Windows build includes the Go runtime. Its notice is in [GO-LICENSE.txt](../GO-LICENSE.txt).
