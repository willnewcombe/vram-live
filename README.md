# VRAM Live

**VRAM Live is a free video memory test for desktop NVIDIA GeForce RTX 30 and 40 series cards.** If errors repeat, it can try to keep games away from the faulty areas by reserving up to 2 GiB while you play. That’s a **hold**.

[**Download 3.11 beta 3 for Windows 11 x64 (ZIP)**](https://github.com/willnewcombe/vram-live/releases/download/v3.11.0-beta.3/VRAM-Live311-windows-amd64.zip) · [Setup guide](https://willnewcombe.github.io/vram-live/) · [Check my GPU](#will-it-work-on-my-pc) · [First run](#first-run) · [Read my result](#can-i-play-now)

**Updating from 3.11 beta 2?** Choose **Updates → Check now → Download for next launch**. When ready, close games and GPU tests, then choose **Update and restart**. [Other versions](#keep-vram-live-up-to-date)

> [!WARNING]
> A scan can crash an unstable PC. Save your work and back up important files. This experiment cannot repair VRAM. Windows can move memory, so crashes and corruption remain possible. Avoid critical work on a faulty GPU.

![Example learned hold with six suspect buffers and 122 in reserve.](docs/overview.svg)

## Will it work on my PC?

In Task Manager (**Ctrl + Shift + Esc**), check **Performance → GPU** for the model and **Dedicated GPU memory**.

| Desktop GPU | First scan |
| --- | --- |
| **RTX 3090 Ti, 24 GB** | **Original hold** looks for a pattern seen on one 3090 Ti. A match triggers a 2 GiB reservation and a fresh memory test. |
| **Other eligible RTX 30 and 40 series, 8 to 24 GB** | **Scan only** runs 68 checks, releases all test memory and saves a local report. Monitoring ends there. |

[Learn & hold](#learn-a-fault-pattern) is optional on both. Learning and heat pauses have only been tested in simulation.

<details>
<summary>Supported models and driver requirements</summary>

- **RTX 30 series** · 3050, 3060, 3060 Ti, 3070, 3070 Ti, 3080, 3080 Ti, 3090 and 3090 Ti.
- **RTX 40 series** · 4060, 4060 Ti, 4070, 4070 SUPER, 4070 Ti, 4070 Ti SUPER, 4080, 4080 SUPER, 4090 and 4090 D.

You need Windows 11 x64, exactly one GPU visible to CUDA, compute capability 8.6 or 8.9 and an NVIDIA driver with CUDA and NVML. Laptop GPUs and 6 GB cards are outside this beta. No CUDA Toolkit, administrator access or GitHub account needed.

[How VRAM Live checks your GPU](internal/worker/profile.go) · [Request another card](https://github.com/willnewcombe/vram-live/issues/new?template=feature_request.md)

</details>

## First run

1. **Close games, OCCT and fullscreen apps.** Keep cooling clear and stay nearby. The scan can use up to 85% of VRAM.
2. [Download the Windows ZIP](https://github.com/willnewcombe/vram-live/releases/download/v3.11.0-beta.3/VRAM-Live311-windows-amd64.zip) and [check its hash](#check-the-download). Windows may warn you about this unsigned beta.
3. Right-click the ZIP, choose **Extract All** and select a permanent local folder you can write to. Run `VRAM-Live.exe` there. Keep the filename for updates and sign-in.
4. Scanning starts automatically when idle. **Keep games closed** through the final checks. Press **F1** for help. **X** hides the dashboard. Click the tray icon to reopen it.

**3090 Ti only** · **Controls → Start at Windows sign-in** defaults to On after the first GPU and sensor checks. An Off choice from 3.4 onwards carries over.

## Can I play now?

Check **Overview** for the live result. **Overall progress** reaching 100% only tells you the scan finished. **View report** shows a snapshot.

| What you see | What to do |
| --- | --- |
| **Blue · Waiting or scanning** | Keep games closed. [See what’s delaying the scan](docs/status-guide.md#before-a-scan). |
| **Blue · No errors observed** | This sample passed. **Scan only** leaves nothing reserved and can miss intermittent faults. |
| **Teal · Active hold** | Try a game cautiously. Keep VRAM Live running. A 3090 Ti [partial match](docs/troubleshooting.md#can-i-play-with-a-partial-match) reserves the second region without confirming it. |
| **Amber · Heat, changed errors or a shifted hold** | Stop GPU work. Leave VRAM Live open. A shifted hold stays unverified. |
| **Red · Errors, stopped test or released hold** | Stop GPU work. Check the reason and report. No valid hold remains. |
| **Grey · Paused or suspended** | After a manual pause, choose **Resume scan** when ready. |

**Stop at the first glitch, driver reset, amber or red warning.** At 80 °C core, [Heat pause](docs/troubleshooting.md#what-is-a-heat-pause) keeps an active hold reserved but unverified. Scans and extended checks stop. At 85 °C core or 96 °C memory, holds end too.

**Pause & release**, **Exit & release memory** and **Rescan when idle** all release the hold immediately.

## Learn a fault pattern

Close GPU apps. Choose **Learn & hold** on **Overview** after **Errors detected**. On a 3090 Ti, look under **Controls** during a hold or after a failed pattern match with errors. Switching modes releases your current hold.

Each attempt starts from scratch. **Learned hold active** means the errors repeated under load and again in isolation, while a fresh sample stayed clean. [Why did learning stop?](docs/troubleshooting.md#why-did-learning-stop) · [How learning works](docs/how-it-works.md#automatic-fault-pattern-learning)

To switch back, choose **Controls → Return to default**, then **Resume scan**.

## How long after waking my PC?

Sleep ends a hold. The original 3090 Ti mode rescans unless manually paused. Learning restarts only after an active learned hold. **Scan only** needs a manual start.

Allow **about 18 seconds before scanning** on an idle PC. That includes a 12-second wake delay and four quiet GPU readings. **Time to result** includes that wait plus the [estimated scan time](docs/troubleshooting.md#how-long-until-i-can-play) based on up to five comparable local scans.

- **Show dashboard after wake** opens Overview once without taking focus when the desktop is clear. Turn it off in **Controls** to stay in the tray.
- **Notify when ready** requests one silent alert if this scan reaches teal. Windows may hide it. Check Overview before playing.

## What changed in 3.11 beta 3?

- If desktop activity interrupts an automatic scan in the original 3090 Ti mode, it can [retry once](docs/troubleshooting.md#why-did-the-scan-restart) when idle. **Pause** cancels it.
- **Held check** and **Fresh follow-up** show the ages of the latest check inside the hold and the last successful sample outside it. Missed samples wait for idle time.
- **Faults by °C** shows how often extra errors appeared at each core temperature in the original hold. **View report → Compare discovery scans** compares up to eight earlier local scans. [Read a session](docs/how-it-works.md#check-a-session)

## Keep VRAM Live up to date

**Automatic updates** are off by default. Enable them for checks at launch and every 24 hours. Verified downloads install on exit and never force a restart.

| Installed version | How to update |
| --- | --- |
| 3.10 or later | **Updates → Check now → Download for next launch**. Once ready, close GPU apps and choose **Update and restart**. |
| 3.8 or 3.9 | Download as above. When ready, close GPU apps, exit from the tray and reopen `VRAM-Live.exe`. |
| 3.7 or earlier | [Upgrade manually once](docs/troubleshooting.md#how-do-i-upgrade). |

Restarting releases any hold and starts a fresh default scan when idle. Check **Updates → Installed** for `v3.11.0-beta.3`. [How updates work](docs/how-it-works.md#how-updates-work) · [Cancel an update](docs/troubleshooting.md#how-do-i-cancel-an-update)

## Check the download

<details>
<summary>Verify the Windows ZIP in PowerShell</summary>

Run this command in PowerShell from the download folder.

```powershell
Get-FileHash -Algorithm SHA256 .\VRAM-Live311-windows-amd64.zip
```

Compare the result with the ZIP line in the [3.11 beta 3 checksums](https://github.com/willnewcombe/vram-live/blob/v3.11.0-beta.3/release/SHA256SUMS), ignoring capitalisation. If it differs, do not run the file. The updater checks both ZIP and executable hashes against this GitHub project. There is no independent publisher signature.

</details>

## Could bad VRAM be causing my game crashes?

I built this after OCCT found VRAM errors on my 3090 Ti. Flickering textures, coloured squares and DirectX errors can have several causes. [Compare your results with OCCT](docs/troubleshooting.md#how-do-i-test-vram-for-gpu-artifacts-or-crashing-games).

## Share a result or get help

Scans work offline and reports stay on your PC. [Share a GPU result](https://github.com/willnewcombe/vram-live/issues/new?template=card_report.md) or [report a problem](https://github.com/willnewcombe/vram-live/issues/new/choose) with your card model, app version and status text. **Keep reports, ZIPs, logs and personal details private.**

[Status guide](docs/status-guide.md) · [Troubleshooting](docs/troubleshooting.md) · [How it works](docs/how-it-works.md) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [Beta 3 release](https://github.com/willnewcombe/vram-live/releases/tag/v3.11.0-beta.3) · [Plain-text guide](llms.txt) · [Release metadata](release/vram-live.json)

## Licence

[MIT](LICENSE). Keep the copyright and licence notice with copies. The included Go runtime has its [own notice](release/GO-LICENSE.txt).
