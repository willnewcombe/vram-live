# VRAM Live

**VRAM Live tests your graphics card and tries to keep games away from faulty video memory.** It’s free for Windows 11 x64.

**[Learn & hold](#learn-a-fault-pattern) starts automatically** on supported desktop NVIDIA GeForce RTX 30 and 40 series cards with 8 to 24 GB of VRAM, including the RTX 3060, 3080, 3090, 4070 and 4090. It looks for repeatable errors on your card, tries to reserve the affected areas and tests fresh memory. The **RTX 3090 Ti** keeps its original mode by default, with Learn & hold available in Controls.

[**Download 3.13 for Windows 11 x64 (ZIP)**](https://github.com/willnewcombe/vram-live/releases/download/v3.13.0/VRAM-Live313-windows-amd64.zip) · [Setup guide](https://willnewcombe.github.io/vram-live/) · [Check my GPU](#will-it-work-on-my-pc) · [First run](#first-run) · [Read my result](#can-i-play-now)

**Updating from 3.12?** Choose **Updates → Check now → Download for next launch**. When ready, close games and GPU tests, then choose **Update and restart**. [Other versions](#keep-vram-live-up-to-date)

> [!WARNING]
> A scan can crash an unstable PC. Save your work and back up important files. Both hold modes are experimental and cannot repair VRAM. Windows can move memory, so crashes and corruption remain possible. Avoid critical work on a faulty GPU.

![Example learned hold with six suspect buffers and 26 in reserve.](docs/overview.svg)

## Will it work on my PC?

In Task Manager (**Ctrl + Shift + Esc**), check **Performance → GPU** for the model and **Dedicated GPU memory**.

| Desktop GPU | First scan |
| --- | --- |
| **Supported RTX 30 and 40 series, 8 to 24 GB, except the 3090 Ti** | **Learn & hold** starts automatically. If the first 68 sweeps find repeatable errors that fit the memory budget, the app tries to reserve those areas and tests fresh memory. A clean first scan finishes with no hold. |
| **RTX 3090 Ti, 24 GB** | **Original hold** looks for a pattern seen on one 3090 Ti. A match normally reserves 2 GiB and triggers a fresh memory test. A wider pattern can [need up to 2.5 GiB](docs/troubleshooting.md#why-did-selection-stop-or-move) and stays amber. [Learn & hold is optional](#learn-a-fault-pattern). |

Prefer a one-off test? On cards other than the 3090 Ti, select [Scan only](#learn-a-fault-pattern) in Controls. Learning and heat pauses have only been tested in simulation.

<details>
<summary>Supported models and driver requirements</summary>

- **RTX 30 series** · 3050, 3060, 3060 Ti, 3070, 3070 Ti, 3080, 3080 Ti, 3090 and 3090 Ti.
- **RTX 40 series** · 4060, 4060 Ti, 4070, 4070 SUPER, 4070 Ti, 4070 Ti SUPER, 4080, 4080 SUPER, 4090 and 4090 D.

You need Windows 11 x64, exactly one GPU visible to CUDA, compute capability 8.6 or 8.9 and an NVIDIA driver with CUDA and NVML. Laptop GPUs and 6 GB cards are unsupported. No CUDA Toolkit, administrator access or GitHub account needed.

[How VRAM Live checks your GPU](internal/worker/profile.go) · [Request another card](https://github.com/willnewcombe/vram-live/issues/new?template=feature_request.md)

</details>

## First run

1. **Close games, OCCT and fullscreen apps.** Keep cooling clear and stay nearby. The scan can use up to 85% of VRAM.
2. [Download the Windows ZIP](https://github.com/willnewcombe/vram-live/releases/download/v3.13.0/VRAM-Live313-windows-amd64.zip) and [check its hash](#check-the-download). Windows may warn you about this unsigned app.
3. Right-click the ZIP, choose **Extract All** and select a permanent local folder you can write to. Run `VRAM-Live.exe` there. Keep the filename for updates and sign-in.
4. Scanning starts automatically when idle. **Keep games closed** through the final checks. Press **F1** for help. **X** hides the dashboard. Click the tray icon to reopen it.

**3090 Ti only** · **Controls → Start at Windows sign-in** defaults to On after the first GPU and sensor checks. An Off choice from 3.4 onwards carries over.

## Can I play now?

Check **Overview** for the live result. **Overall progress** reaching 100% only tells you the scan finished. **View report** shows a snapshot.

| What you see | What to do |
| --- | --- |
| **Blue · Waiting or scanning** | Keep games closed. [See what’s delaying the scan](docs/status-guide.md#before-a-scan). |
| **Blue · No errors observed** | The sample passed and all memory was released. Intermittent faults can still slip through. |
| **Teal · Active hold** | Try a game cautiously. Keep VRAM Live running. A 3090 Ti [partial match](docs/troubleshooting.md#can-i-play-with-a-partial-match) reserves the second region without confirming it. |
| **Amber · Heat, changed errors, shifted or expanded hold** | Stop GPU work. Leave VRAM Live open. Shifted and expanded holds stay unverified. |
| **Red · Errors, stopped test or released hold** | Stop GPU work. Check the reason and report. No valid hold remains. |
| **Grey · Paused or suspended** | After a manual pause, choose **Resume scan** when ready. |

**Stop at the first glitch, driver reset, amber or red warning.** At 80 °C core, [Heat pause](docs/troubleshooting.md#what-is-a-heat-pause) keeps an active hold reserved but unverified. Scans and extended checks stop. At 85 °C core or 96 °C memory, holds end too.

**Pause & release**, **Exit & release memory** and **Rescan when idle** all release the hold immediately.

## Learn a fault pattern

**Keep games closed and let the scan finish.** Learn & hold uses the errors it finds in this scan. Your card doesn’t have to match the original 3090 Ti pattern.

When every affected area fails repeatedly and fits within the budget, VRAM Live keeps those buffers and a margin. For example, a single affected 16 MiB buffer on an RTX 4060 typically reserves **272 MiB** including the margin. Larger patterns can use up to 10% of the tested sample, capped at 2 GiB.

**Learned hold active** means the errors repeated under load and in isolation, while a fresh sample stayed clean. An error-free first scan ends in blue, with no hold. Weak, scattered or changing errors can stop the attempt. [Why did learning stop?](docs/troubleshooting.md#why-did-learning-stop) · [How learning works](docs/how-it-works.md#automatic-fault-pattern-learning)

- **Just testing?** On supported cards other than the 3090 Ti, **Controls → Scan only** releases any hold and pauses. Choose **Resume scan** for one round and a local report. After **Errors detected**, choose **Learn & hold** to start over. Exiting and reopening the app restores automatic learning.
- **RTX 3090 Ti** keeps its original routine. Learning remains optional under **Controls** during a hold or after a failed pattern match with observed errors. Switching releases the hold. Use **Return to default → Resume scan** to restore the original routine.

## How long after waking my PC?

Sleep ends a hold. The original 3090 Ti mode rescans unless manually paused. Learning restarts only after an active learned hold. **Scan only** needs a manual start.

Allow **about 18 seconds before scanning** on an idle PC. That includes a 12-second wake delay and four quiet GPU readings. **Time to result** includes that wait plus the [estimated scan time](docs/troubleshooting.md#how-long-until-i-can-play) based on up to five comparable local scans.

- **Show dashboard after wake** opens Overview once without taking focus when the desktop is clear. Turn it off in **Controls** to stay in the tray.
- **Notify when ready** requests one silent alert if this scan reaches teal. Windows may hide it. Check Overview before playing.

## What changed in 3.13?

- **RTX 3090 Ti, 24 GB** keeps its usual 2 GiB selection. If a repeated fault outside that range needs more room, the original mode can automatically reserve the smallest range that fits, up to 2.5 GiB. **Expanded hold** stays amber. Keep games closed even if fresh checks pass.
- **View report** shows which extra faults recur at different GPU core temperatures, separately for discovery and monitoring. A clean check counts too. [Read a session](docs/how-it-works.md#check-a-session)
- The new behaviour has been tested in simulation. Learn & hold, the temperature limits and the fresh-memory checks are unchanged.

## Keep VRAM Live up to date

**Automatic updates** are off by default. Enable them for checks at launch and every 24 hours. Verified downloads install on exit and never force a restart.

| Installed version | How to update |
| --- | --- |
| 3.10 or later | **Updates → Check now → Download for next launch**. Once ready, close GPU apps and choose **Update and restart**. |
| 3.8 or 3.9 | Download as above. When ready, close GPU apps, exit from the tray and reopen `VRAM-Live.exe`. |
| 3.7 or earlier | [Upgrade manually once](docs/troubleshooting.md#how-do-i-upgrade). |

Restarting releases any hold and starts a fresh default scan when idle. Versions 3.8 to 3.11 update to 3.12 first. Check again after restarting to get 3.13. Check **Updates → Installed** for `v3.13.0`. [How updates work](docs/how-it-works.md#how-updates-work) · [Cancel an update](docs/troubleshooting.md#how-do-i-cancel-an-update)

## Check the download

<details>
<summary>Verify the Windows ZIP in PowerShell</summary>

Run this command in PowerShell from the download folder.

```powershell
Get-FileHash -Algorithm SHA256 .\VRAM-Live313-windows-amd64.zip
```

Compare the result with the ZIP line in the [3.13 checksums](https://github.com/willnewcombe/vram-live/blob/v3.13.0/release/SHA256SUMS), ignoring capitalisation. If it differs, do not run the file. The updater checks both ZIP and executable hashes against this GitHub project. There is no independent publisher signature.

</details>

## Could bad VRAM be causing my game crashes?

I built this after OCCT found VRAM errors on my 3090 Ti. Flickering textures, coloured squares and DirectX errors can have several causes. [Compare your results with OCCT](docs/troubleshooting.md#how-do-i-test-vram-for-gpu-artifacts-or-crashing-games).

## Share a result or get help

Scans work offline. The optional journal saves entries in your browser profile. **View report → Game journal & compatibility** lets you review a short summary before you copy it. Sharing is manual. [Share a GPU result](https://github.com/willnewcombe/vram-live/issues/new?template=card_report.md) or [report a problem](https://github.com/willnewcombe/vram-live/issues/new/choose) with your card model, app version and status text. **Keep reports, ZIPs, logs, journal backups and personal details private.**

[Status guide](docs/status-guide.md) · [Troubleshooting](docs/troubleshooting.md) · [How it works](docs/how-it-works.md) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [3.13 release](https://github.com/willnewcombe/vram-live/releases/tag/v3.13.0) · [Plain-text guide](llms.txt) · [Release metadata](release/stable.json)

## Licence

[MIT](LICENSE). Keep the copyright and licence notice with copies. The included Go runtime has its [own notice](release/GO-LICENSE.txt).
