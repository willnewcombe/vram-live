# VRAM Live changes

## [3.13](https://github.com/willnewcombe/vram-live/releases/tag/v3.13.0)

- The original RTX 3090 Ti mode retains the same 128 buffers whenever the standard or shifted selection fits. If only the width fails, it can now keep the smallest complete range with four spare buffers at each end, up to 160 buffers (2.5 GiB). This happens once during discovery. It never grows a live hold.
- **Expanded hold** shows the exact size in MiB and every selected buffer on the map. Like a shifted hold, it stays amber and unverified. Stop GPU work. Weak outlying evidence, insufficient room for the guards, inadequate fresh coverage or a fresh error can still stop the session.
- Local reports group discovery sweeps by GPU core temperature in all modes. The original mode also shows where extra faults occurred in discovery and during quick checks, with separate totals for the two kinds of test. Temperature and load may change together.
- Learn & hold, startup, wake behaviour, heat limits and fresh verification requirements remain unchanged. Tested in simulation and cross-compiled for Windows x64. Expanded holds still need testing on real hardware.

## [3.12](https://github.com/willnewcombe/vram-live/releases/tag/v3.12.0)

- Version numbers now appear without a beta label. Older installations may still show the old label during this update. Both hold modes remain experimental.
- Supported desktop cards other than the RTX 3090 Ti start **Learn & hold** automatically. Repeatable, local errors can proceed directly to verification. A clean first round ends in blue without a hold. Choose **Scan only** in Controls or the tray, then **Resume scan** for a one-off test.
- A learned hold on those cards now adapts to the current sample. A single affected buffer typically reserves 272 MiB. No failing buffer or required neighbour can be dropped to fit the 10% or 2 GiB limits.
- The RTX 3090 Ti keeps its original default routine, 2 GiB hold, sign-in behaviour and separate manual learning option.
- Reports describe the discovery pattern and compare relative error positions across earlier dates. Learn & hold and Scan only reports also group errors by GPU core temperature. Earlier results never choose new buffers.
- The optional **game journal** compares crashes and visual glitches per 10 hours of self-reported play. Entries stay in your browser profile. You can preview a compatibility summary before choosing whether to share it.
- The new behaviour has simulation coverage. Native Windows behaviour and results on real cards still need testing.

## [3.11 beta 3](https://github.com/willnewcombe/vram-live/releases/tag/v3.11.0-beta.3)

- The original RTX 3090 Ti mode can retry once after desktop activity interrupts an automatic scan. Overview shows the reason and the interrupted stage. Pause cancels the retry. A stop, fault or temperature warning cannot request this retry.
- Overview separates the most recent held check from the last successful fresh follow-up. Both hold modes catch up on a missed sample when idle. The larger automatic recheck keeps priority.
- **Faults by °C** groups all quick checks in the current original hold by core temperature. Heat pauses show elapsed time and count.
- Local reports include the launch trigger, earlier discovery comparisons, every outlying buffer for a refused selection, and CPU pass timings.
- **Time to result** uses up to five matching local timings across launches. CPU data generation uses up to four threads and clean reads use whole-page comparison. Coverage, selection rules and temperature limits stay the same.
- Tested with synthetic readings and cross-compiled for Windows x64. Actual timings and native behaviour depend on the PC.

## [3.11 beta 2](https://github.com/willnewcombe/vram-live/releases/tag/v3.11.0-beta.2)

- **Time to result** includes the remaining wake delay, quiet GPU checks and estimated scan time. A busy reading hides the estimate until the GPU settles.
- **Overview** distinguishes high GPU activity from a shortage of free VRAM and shows how much more memory the scan needs.
- After wake, the app asks Windows to show Overview once even if the window was already open behind another app. The delay screen explains when to try a game and clears the previous scan’s report shortcut. Earlier reports remain in the results folder.

## [3.11 beta 1](https://github.com/willnewcombe/vram-live/releases/tag/v3.11.0-beta.1)

- **[One progress bar](docs/troubleshooting.md#how-long-until-i-can-play)** follows the whole scan, including fresh memory and final hold checks. Overview explains what’s delaying a scan and estimates time remaining once enough timings are available.
- **Notify when ready** is now on Overview during either hold scan. Click once to request a silent alert if this scan reaches teal.
- **[After wake](docs/troubleshooting.md#does-the-hold-survive-sleep-or-closing-the-window)**, Overview can open once for an automatic rescan without taking focus. Turn off **Controls → Show dashboard after wake** to keep rescans in the tray.
- The same tests and hold rules still apply. Wait for a teal result before trying a game with a hold.

## [3.10 beta](https://github.com/willnewcombe/vram-live/releases/tag/v3.10.0-beta.1)

- **Update and restart** now appears when a manual or automatic download is ready. Close games first. VRAM Live ends the current scan or hold, updates in place and reopens. The default scan starts when the GPU is idle.
- **Still playing?** Leave it queued. Downloads never force a restart. The update can still install when you exit.
- **[Coming from 3.8 or 3.9?](docs/troubleshooting.md#how-do-i-upgrade)** Exit from the tray and reopen the same `VRAM-Live.exe` once to finish upgrading. The new button is available for your next update.

## [3.9 beta](https://github.com/willnewcombe/vram-live/releases/tag/v3.9.0-beta.1)

- **[Heat pause](docs/troubleshooting.md#what-is-a-heat-pause)** keeps suspect memory reserved at 80 °C core during both the original 3090 Ti hold and Learn & hold. Testing pauses, temperature checks continue and the dashboard turns amber. Stop GPU work and leave VRAM Live open.
- **Heat recheck** tests the same buffers after 30 continuous seconds at or below 75 °C core and below 92 °C memory when available. Wait for teal. Earlier warnings about extra faults still apply.
- At 85 °C core during monitoring or 96 °C memory at any stage, the app releases the hold. Scans, initial verification and the optional 60-minute check still stop at 80 °C core.
- **[Upgrade from 3.8](docs/troubleshooting.md#how-do-i-upgrade)** in **Updates**. Choose **Check now** then **Download for next launch**, or enable **Automatic updates**. Once ready, exit from the tray after playing and reopen the same `VRAM-Live.exe`.

## [3.8 beta](https://github.com/willnewcombe/vram-live/releases/tag/v3.8.0-beta.1)

- **[Updates](README.md#keep-vram-live-up-to-date)** lets you check for new betas from the dashboard or tray. Automatic updates start Off. Switch them on for checks at launch and every 24 hours while the app is open.
- Keep playing while the update waits. When you exit the tray app, VRAM Live replaces its executable for the next launch. The updater never asks a running game to close or restarts an active hold.
- **[Upgrade manually once from 3.7 or earlier](docs/troubleshooting.md#how-do-i-upgrade)**. The new executable keeps the name `VRAM-Live.exe` across updates. You can leave your Windows sign-in preference alone.
- The [download checks](docs/how-it-works.md#how-updates-work) use GitHub release metadata and SHA-256. The beta remains unsigned. Native Windows installation and recovery still need real-world testing.

## [3.7 beta](https://github.com/willnewcombe/vram-live/releases/tag/v3.7.0-beta.1)

- **[Learn & hold](docs/status-guide.md#learn-and-hold)** lets any supported desktop RTX 30 or 40 series card try the workaround. The app learns which areas repeatedly return bad data during a fresh scan. It can keep up to four separate groups of suspect buffers in use while you play.
- A teal **Learned hold active** requires the errors to repeat under load and with the held buffers alone. The fresh memory sample must stay clean. If the pattern changes or fresh memory fails, the learned hold ends.
- The reservation scales with the amount tested, up to 2 GiB. An active learned hold starts over after a detected wake. No saved memory addresses are used.
- Opening the app still starts **Scan only** or the original **RTX 3090 Ti** experiment. Learning is optional. [How it works](docs/how-it-works.md#automatic-fault-pattern-learning) explains its limits and why Windows can still move memory.
- The new mode has simulation coverage only. It cannot guarantee a stable game or repair a card.

## [3.6 beta](https://github.com/willnewcombe/vram-live/releases/tag/v3.6.0-beta.1)

- **One Windows download, two modes.** Eligible desktop GeForce RTX 30 and 40 series cards with 8 to 24 GB of VRAM can run the CUDA memory test. The app requires one CUDA-visible card with compute capability 8.6 or 8.9. Laptop GPUs are outside this beta.
- **[Scan only](docs/status-guide.md#scan-only)** runs once after you open the app and the GPU is idle. It checks 68 sweeps, releases its buffers and leaves a local report. There is no sign-in registration, automatic wake scan or hold in this mode.
- **[Experimental hold](docs/status-guide.md#experimental-hold)** stays exclusive to the 24 GB RTX 3090 Ti. It still requires a specific repeatable pattern. [Upgrading?](docs/troubleshooting.md#how-do-i-upgrade) Keep the old sign-in switch as it is.
- The [troubleshooting guide](docs/troubleshooting.md#how-do-i-test-vram-for-gpu-artifacts-or-crashing-games) explains what errors can tell you about graphical glitches and crashes. A clean test cannot guarantee stability.
- Beta coverage includes simulations. The hardware checks do not establish that every qualifying card has been tested in person.

## [3.5 beta](https://github.com/willnewcombe/vram-live/releases/tag/v3.5.0-beta.1)

- Open the **Status guide** from the dashboard with **F1** to see what to do next. The [online guide](docs/status-guide.md) covers each message in detail.
- When an extra group of errors falls outside the usual range, VRAM Live can shift its selection within the same 2 GiB limit. A shifted hold remains **amber and unverified**. A new error in fresh memory still ends the session.
- The local report shows the spread of discovery errors even when selection fails. Compare how many unexpected regions failed again under load and with the held buffers alone.
- Coming from the [3.2 public beta](https://github.com/willnewcombe/vram-live/releases/tag/v3.2.0-beta.1)? Review the [upgrade steps](docs/troubleshooting.md#how-do-i-upgrade). This release includes the status colours, heat alerts and automatic startup changes described below.

## 3.4 beta test build

- [Upgrade](docs/troubleshooting.md#how-do-i-upgrade) by exiting the old tray app and opening the new copy. You can leave the old sign-in switch alone.
- **Start at Windows sign-in** now defaults to On after the first GPU and sensor checks. The app updates one recognised older entry in place and remembers an Off choice from 3.4 onwards. Windows can disable startup independently.
- Track elapsed time and overall progress across both rounds. Choose **Notify when ready** from the tray for one silent notification if the scan reaches teal.
- New reports share `%LOCALAPPDATA%\VRAM-Live\Results`. Older reports stay in place.

## 3.3 beta test build

- Both active holds now use teal. **Partial match** means the second region remains reserved but unconfirmed. You can try gaming cautiously. The evidence needed to confirm the second pattern has not changed.
- Amber now means stop GPU work. It covers changed errors and a new temperature warning at 78 °C core or 92 °C memory. Red means there is no active hold. The release limits remain 80 °C core and 96 °C memory when available.
- Heat alerts request silent Windows notifications and leave the game in focus. Windows may hide them. **Controls** keeps the last heat stop visible until you exit.
- After an eligible heat stop during monitoring, [one automatic fresh scan](docs/troubleshooting.md#what-happens-after-a-heat-stop) can run once the PC is cool and idle. Pause cancels recovery. Fullscreen detection is best effort.
- **Session history** in the local report shows temperature peaks and the timing of unexpected errors across a session.
- 3.3 keeps its own results folder.

## [3.2 beta](https://github.com/willnewcombe/vram-live/releases/tag/v3.2.0-beta.1)

- Open directly into the normal scan with a native dashboard. Startup at Windows sign-in stays optional and opens in the tray.
- See memory usage, temperature history, scan progress and a map of all 128 held buffers. The hold grows from 1,792 MiB to 2,048 MiB.
- Distinguish new errors in memory already held from errors in fresh memory. A new region inside a hold now prompts an amber warning and an idle recheck while the main evidence holds. Even a clean recheck leaves the warning in place. A fresh allocation error ends the hold.
- Inspect the local HTML report alongside CSV data. If an open ZIP blocks an update, the next snapshot retries it.

## [3.1 beta](https://github.com/willnewcombe/vram-live/tree/v3.1.0-beta.1)

Windows tray experiment with two-pattern matching, an optional extended check and a fresh scan after a detected wake.
