# How VRAM Live tries to keep games away from faulty VRAM

[First run](../README.md#first-run) · [Status guide](status-guide.md) · [Troubleshooting](troubleshooting.md) · [Build and test](../CONTRIBUTING.md)

On the 24 GB RTX 3090 Ti, VRAM Live tries to keep games away from memory that repeatedly returns incorrect data. It does this by keeping the suspect allocations in use while you play. This is the **experimental hold**. The app checks for errors again in fresh allocations to see whether the problem still shows up elsewhere.

Every supported card starts with the same test. VRAM Live allocates video memory through CUDA, writes known patterns and reads them back. A mismatch means the test read a different value from the one it expected. It can reveal corruption during a test without explaining a particular game crash.

## How the app chooses a test

The Windows 11 x64 build needs one CUDA-visible desktop NVIDIA GeForce RTX 30 or 40 series GPU with 8 to 24 GB of VRAM and compute capability 8.6 or 8.9. Laptop models are outside this beta. The NVIDIA driver must supply CUDA and NVML. Passing the device checks means the app can attempt a test. Simulations check software behaviour without validating every eligible GPU on Windows.

**One round** combines four CPU passes and 64 GPU sweeps. VRAM Live uses its own 16 MiB buffers, aiming to test up to 85% of the reported VRAM while leaving at least 2 GiB free. Other apps and the driver can reduce the amount available. Each sweep checks one pattern across the sample. More sweeps test more patterns, with no guarantee of touching every physical memory location.

**Scan only** runs that round on eligible cards other than the 24 GB RTX 3090 Ti. The test needs enough free space for at least half the reported VRAM plus the 2 GiB reserve. Open the app manually with games and other GPU tests closed. It waits for the GPU to be idle, tests once, releases the buffers and leaves a local report. There is no sign-in registration, automatic wake scan, hold or background monitoring in this mode. [Interpret the results](status-guide.md#scan-only).

**Experimental hold** is specific to the 24 GB RTX 3090 Ti. On one card, a group of errors kept returning within a predictable span of allocations. Keeping those buffers allocated might leave fewer errors in the remaining memory. The app tests that idea by checking freshly allocated memory while the suspect buffers are still in use. Matching rules from one card may fail on another. Even an error-free fresh sample cannot show what memory a game will receive.

**A buffer index is an allocation number.** It cannot tell you a chip number or physical page address. The Windows GPU memory manager and driver can change the physical backing of an allocation. Even when the app finds the same error twice, it cannot fence off that address for a game. A failed match or a clean sample cannot rule out faulty hardware.

## Sign-in and upgrades on the RTX 3090 Ti

Open the extracted executable manually from a permanent local folder. The app checks GPU compatibility and sensor readings before setting up automatic startup. At sign-in, VRAM Live starts in the tray and waits for a quiet GPU. It still needs to find and verify a fresh hold.

VRAM Live records the sign-in choice under `HKEY_CURRENT_USER\Software\VRAMLive`. Its startup command uses the current user's `Software\Microsoft\Windows\CurrentVersion\Run` key. On upgrade, the app can update one recognised older command to point to the new executable. Keeping the entry name lets Windows retain its own startup setting. The app leaves ambiguous or unfamiliar entries alone. If a previously managed entry is removed elsewhere, the app waits for you to switch it on again. See [startup troubleshooting](troubleshooting.md#why-didnt-the-app-start-at-sign-in).

An Off choice made in 3.4 or later persists across upgrades. Earlier versions left no record of turning startup off, so the new default can apply once. The app runs from the extracted folder. It does not install another copy or fetch an update.

## Reading the hold dashboard

During a 3090 Ti scan, **Overview** shows elapsed time and overall progress. The two bars track discovery and verification. The overall count covers 136 sweeps. The counter in the ring starts again for the verification round. Individual sweeps take different amounts of time. Right-click the tray icon and choose **Notify when ready** for a single silent notification if the scan reaches an active teal hold. Check the dashboard before launching a game, as the state can change.

The map shows the 128 selected buffers in allocation order. Hover to see a buffer number and its role. Each tile represents 16 MiB. **Main**, **Second** and **Extra** mark observed errors. **Reserve** marks the other selected buffers. A tile can contain more than one faulty 1 MiB region. A buffer number is meaningful only within its session. The map keeps earlier observations, even when a later probe is quiet.

**Controls** shows the most recent main and secondary counts and the highest number of unexpected 1 MiB regions seen together. The short graph beside GPU core shows recent readings. A missing memory temperature sensor displays as N/A. Use Tab, Shift+Tab, Enter or Space for keyboard controls and the left and right arrows to switch tabs. Press F1 for the status guide.

**Teal** means a hold is active and you can try gaming cautiously. A **Partial match** keeps the second region reserved without confirming the second pattern. **Both patterns matched** means the second pattern repeated during a full comparison. Either result can change during play. Stop on any glitch, driver reset or amber or red warning.

## What runs automatically

These steps apply only to the 24 GB RTX 3090 Ti.

- **Discovery** uses the first 68 sweeps to look for a repeatable group of errors. The main pattern needs at least three strongly failing buffers within a 13-buffer window.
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

During normal 3090 Ti monitoring a heat stop can start [one cooldown and fresh scan](troubleshooting.md#what-happens-after-a-heat-stop). The previous worker exits and releases its allocations. The replacement waits for 60 seconds of cool readings with at least 22,912 MiB free, less than 25% GPU load and no detected fullscreen activity. Starting the scan also requires 60 seconds without user input. The new session rediscovers the pattern from scratch.

Pause cancels recovery. A second heat stop cannot keep the app in a retry loop. Heat during discovery, verification or an extended test, fresh allocation errors and sensor failures do not trigger this recovery. A memory sensor that was never available leaves a gap in monitoring. Losing a previously available reading stops the check.

## How the app checks for games

The Windows worker checks the shell's activity state and the foreground window's size locally. It defers scans and fresh samples when it detects fullscreen activity. For heat recovery it also asks Windows how long it has been since the last input. These checks use no game or keyboard hooks and record no keystrokes or window titles. A windowed or background game can escape detection. A fullscreen video or presentation can also delay a scan. Keep GPU apps closed during scans.

## Check a session

Choose **View report** for a local HTML snapshot. Refresh an already open report to see new snapshots. In **Scan only**, look for the amount tested, sweeps and mismatches.

For a **3090 Ti hold**, use **Discovery summary** to compare the failing buffers with the usual selection. A chunk index reflects the order of allocations in one scan. A mismatch count can include repeated failures at the same location. For a completed pair, **Repeated margin errors** compares the extra 1 MiB regions seen at discovery with those that failed again under load and with the held buffers alone.

**Session history** shows peak temperature readings and, when present, the first, highest and last counts of unexpected regions inside the hold. **Temperature & faults** aligns temperatures with secondary and unexpected fault counts by probe. Probe durations and sweep counts vary. A correlation cannot prove that heat caused an error.

**Open results folder** opens `%LOCALAPPDATA%\VRAM-Live\Results`. Each session has a dated folder and a ZIP. Earlier versions keep their original report folders. The app writes a report during discovery, at full comparisons, when evidence changes, at idle checks and on normal exit. A blocked ZIP export retries at the next snapshot. Use the original folder while the archive is open. The tray and dashboard show the current status.

CSV files record scan chunks, error masks, held probes, temperature samples and verification results. External OCCT and game results are separate. The app does not upload logs. Reports can contain timestamps and diagnostic messages. Review them before sharing. Keep personal results out of version control.

For an independent comparison on the 3090 Ti, wait until scanning has finished and review the status first. Record external test settings, duration, error count and tray status. If the hold is unverified or the main pattern has changed, stop external tests and inspect the report. A clean sample cannot cover every physical memory location.

## Where to inspect the code

| Question | Source |
| --- | --- |
| What changes at Windows sign-in? | [Upgrade and sign-in rules](../internal/startup/startup.go), [Windows settings](../internal/startup/preferences_windows.go), [tray actions](../cmd/vram-live/main_windows.go) |
| Which device is opened? | [Windows CUDA and NVML calls](../internal/worker/device_windows.go) |
| What gets written and checked? | [Scan engine](../internal/worker/engine.go), [CUDA kernel](../internal/worker/gpu/mem.cu) |
| Which buffers stay allocated? | [Selection and evidence checks](../internal/worker/gate.go) |
| What if errors reappear? | [Fresh samples](../internal/worker/fresh.go), [worker](../internal/worker/worker.go), [replay tests](../internal/worker/replay_test.go) |
| What happens on sleep or restart? | [Supervisor](../cmd/vram-live/supervisor.go), [session management](../internal/worker/session.go) |
| How does heat recovery work? | [Temperature limits and cooldown](../internal/worker/temperature.go), [tray recovery](../cmd/vram-live/temperature.go), [Windows activity checks](../internal/desktop/activity_windows.go) |

## Build resources and related projects

The source includes `internal/worker/gpu/mem.cubin`. To regenerate it from `internal/worker/gpu/mem.cu`, run `python internal/worker/gpu/build.py` with CUDA 12.8 NVRTC available. The script also accepts a path to NVRTC. The kernel targets `sm_86`. To regenerate `cmd/vram-live/icon_windows_amd64.syso`, run `python scripts/branding/build.py` with Python 3 and Pillow 13.0.0. Different toolchains may change the checksums.

[VRAM Guard](https://github.com/Holozing1/vram-guard) and [GPU VRAM Quarantine](https://github.com/JoshBolding/gpu-vram-quarantine) explore related approaches. The Windows build includes the Go runtime. Its notice is in [GO-LICENSE.txt](../release/GO-LICENSE.txt).
