# VRAM Live

**Help your games avoid faulty VRAM.**

If your games crash, textures flicker or coloured squares appear on screen, part of your graphics card’s memory (VRAM) could be faulty.

**VRAM Live tries to reserve that memory before your game can use it.** **[Learn & hold](#learn-a-fault-pattern)** looks for areas that repeatedly return bad data on your card. If the same areas fail two more checks and a fresh sample stays clean, the app sets aside up to 2 GiB while you play, including the suspect areas.

This free Windows 11 beta supports eligible **desktop NVIDIA GeForce RTX 30 and 40 series** cards. Windows can move the memory, so games can still hit a fault.

[**Download VRAM Live 3.11 beta 3 for Windows 11 x64 (ZIP)**](https://github.com/willnewcombe/vram-live/releases/download/v3.11.0-beta.3/VRAM-Live311-windows-amd64.zip) · [Illustrated setup](https://willnewcombe.github.io/vram-live/) · [Is my GPU supported?](#will-it-work-on-my-pc) · [Read my result](docs/status-guide.md)

**On 3.11 beta 2, beta 1 or 3.10?** Choose **Updates → Check now → Download for next launch**. When ready, close games and choose **Update and restart**. Check **Updates → Installed** for `v3.11.0-beta.3`. [Upgrading an older version?](docs/troubleshooting.md#how-do-i-upgrade)

I built this after OCCT found VRAM errors on my own 3090 Ti. I’d happily give up a little video memory for a better chance of finishing a game without a crash.

> [!WARNING]
> Save your work before testing. An unstable PC can crash during a scan. This experimental workaround cannot repair faulty VRAM. Back up important files and avoid critical work on a faulty GPU.

## Will it work on my PC?

Press **Ctrl + Shift + Esc** and open **Performance → GPU** in Task Manager. Look for the model at the top and the capacity under **Dedicated GPU memory**. Here’s how the first run differs by card.

| Desktop NVIDIA GeForce GPU | What starts automatically | Optional next step |
| --- | --- | --- |
| **RTX 30 or 40 series, 8 to 24 GB** except the RTX 3090 Ti | **Scan only.** One round of 68 checks, then a local report. All test memory is released. | If you see **Errors detected**, try **Learn & hold**. |
| **RTX 3090 Ti, 24 GB** | **Original hold.** If the errors match a pattern seen on one 3090 Ti, the app sets aside 2 GiB and tests fresh memory. | If your card fails differently, you can try **Learn & hold** instead. |

You need Windows 11 x64, one GPU visible to CUDA, compute capability 8.6 or 8.9 and an NVIDIA driver with CUDA and NVML. No CUDA Toolkit, administrator access or GitHub account needed. This beta excludes laptops, other generations and multi-CUDA-GPU setups. Learn & hold and the heat pause have simulation coverage only. [Request support for another card](https://github.com/willnewcombe/vram-live/issues/new?template=feature_request.md).

<details>
<summary>Which desktop GeForce models does this build recognise?</summary>

- **RTX 30 series** · 3050, 3060, 3060 Ti, 3070, 3070 Ti, 3080, 3080 Ti, 3090 and 3090 Ti.
- **RTX 40 series** · 4060, 4060 Ti, 4070, 4070 SUPER, 4070 Ti, 4070 Ti SUPER, 4080, 4080 SUPER, 4090 and 4090 D.

The app checks the [model, architecture and memory size](internal/worker/profile.go) before scanning. The 6 GB RTX 3050, for example, falls below the 8 GB minimum. Recognising a model does not confirm the workaround will help.

</details>

![Learn & hold example with two groups of errors, six affected buffers and another 122 in reserve.](docs/overview.svg)

## First run

1. **Save your work and close games, OCCT and other GPU apps.** Keep cooling clear and stay nearby. [Upgrading?](docs/troubleshooting.md#how-do-i-upgrade) Exit the old tray app first. Leave its sign-in switch alone.
2. [**Download the Windows ZIP**](https://github.com/willnewcombe/vram-live/releases/download/v3.11.0-beta.3/VRAM-Live311-windows-amd64.zip). On the [release page](https://github.com/willnewcombe/vram-live/releases/tag/v3.11.0-beta.3), choose **VRAM-Live311-windows-amd64.zip** under **Assets**. The source code downloads are for developers.
3. [Check the download](#check-the-download). Right-click the ZIP, choose **Extract All** and pick a permanent local folder you can write to. Open **VRAM-Live.exe** there. Keep that filename for updates and sign-in. This beta is unsigned. Windows may warn you.
4. **Keep games closed.** The scan starts when GPU activity settles and can use up to 85% of VRAM. **Overview** shows what it’s waiting for, then overall progress and a [time estimate](docs/troubleshooting.md#how-long-until-i-can-play). Press **F1** for help. **X** hides the dashboard. Click its tray icon to reopen it.
5. Choose **View report** for the local results. Check **Overview** for the current status. If you’re on a 3090 Ti and you already have a teal hold, you can [skip learning](#can-i-play-now).

## Learn a fault pattern

1. **Keep games closed.** After **Errors detected**, click **Learn & hold** on **Overview**. On a 3090 Ti, look under **Controls** after a hold or a failed pattern match with observed errors. Starting over releases any existing hold.
2. **Wait for a new scan.** VRAM Live looks for repeatable errors on your card and sets aside the affected buffers plus a margin. It checks the same buffers under load and on their own. It also tests a fresh sample.
3. **Wait for “Learned hold active” in teal.** If the errors move, disappear or spread to fresh memory, the attempt ends. [See why learning stopped](docs/troubleshooting.md#why-did-learning-stop).

[Automatic fault-pattern learning](docs/how-it-works.md#automatic-fault-pattern-learning) starts from scratch each time. You never have to enter memory addresses or download a profile.

## Can I play now?

**Scan only** checks the sample once. **No errors observed** means that sample matched. **Errors detected** means some data came back wrong. **Scan stopped** means the test was incomplete. [Read the result](docs/status-guide.md#scan-only) before running another GPU workload.

With either hold, wait for **teal** before cautiously trying a game. Keep VRAM Live running. Stop at the first glitch, driver reset or amber or red warning, even if a previous check looked good.

| What you see | What to do |
| --- | --- |
| **Blue** · Waiting or scanning | Keep games closed. [Help with waiting](docs/troubleshooting.md#why-is-it-stuck-on-waiting-for-an-idle-gpu) |
| **Teal** · Learned hold active | The errors repeated in the held buffers. The fresh sample had no errors. Try cautiously. |
| **Teal** · Partial match (3090 Ti default) | Try cautiously. The main pattern repeated. The second region is reserved but unconfirmed. |
| **Teal** · Both patterns matched (3090 Ti default) | Try cautiously. Both patterns repeated in a full check. |
| **Amber** · Heat pause or Heat recheck | Stop GPU work and leave VRAM Live open. It keeps the suspect memory reserved and [checks it again after cooling](docs/troubleshooting.md#what-is-a-heat-pause). Wait for teal. |
| **Amber** · Near temperature limit, changed errors or a shifted hold | Stop GPU work. Read **Overview**. Extra errors keep the session unverified. |
| **Red** · No valid hold or hold released | Stop GPU work. Read **Overview** and choose **View report** if available. |
| **Grey** · Paused or suspended | Choose **Resume scan** after a manual pause. An active learned hold starts over after a detected wake. |

If the GPU core reaches 80 °C during an active hold, VRAM Live pauses testing and keeps the reservation. The hold stays unverified until a full recheck passes. At 85 °C core or 96 °C memory, it releases the hold. Scans and extended checks still stop at 80 °C core.

During either hold scan, choose **Notify when ready** on **Overview** or in the tray for one silent alert at teal. Alerts leave your game in focus. Windows can hide them, so check the dashboard after long sessions. [Read the status guide](docs/status-guide.md)

**After sleep**, the old hold is gone. When an automatic rescan is due, **Overview** can open once without taking focus. **Time to result** uses the median of up to five recent scans for this GPU model, memory size and mode to estimate the whole wait, including the wake delay and idle checks. If GPU use is high, VRAM is low or the desktop is unavailable, [Overview explains the delay](docs/status-guide.md#before-a-scan).

Turn off **Controls → Show dashboard after wake** to keep it in the tray. [Which scans restart?](docs/troubleshooting.md#does-the-hold-survive-sleep-or-closing-the-window)

**Windows sign-in** defaults to On for the original 3090 Ti mode after the first GPU and sensor checks. Switch it off under **Controls → Start at Windows sign-in**. An Off choice saved in 3.4 or later carries across upgrades.

**To leave learning mode**, use **Controls → Return to default** and then **Resume scan** for the usual test. A new launch always starts in the default mode.

**Want your memory back?** Choose **Pause & release** or **Controls → Exit & release memory**. **Rescan when idle** releases the current hold immediately.

## What changed in 3.11 beta 3?

- **Interrupted scan?** When desktop activity interrupts an eligible automatic 3090 Ti scan, the app releases its buffers, explains the interruption and waits for four quiet readings before one fresh attempt. **Pause** cancels it.
- **How recent is the evidence?** Overview shows separate ages for the last check inside a reservation and the last successful fresh follow-up. Missed samples wait for idle time. In the original 3090 Ti mode choose **Faults by °C** to see how often quick checks saw extra errors at different core temperatures.
- **Did the faults move?** Choose **View report → Compare discovery scans** to compare the relative pattern with up to eight earlier local discoveries. A refused selection lists all outlying buffers. Earlier scans never select memory.
- **How long will it take?** Timing estimates now carry across launches. CPU passes generate and compare the same data faster in simulation. The [report](docs/how-it-works.md#check-a-session) breaks down the time spent. The four CPU passes, 64 GPU sweeps, 2 GiB cap and heat limits are unchanged.

## Keep VRAM Live up to date

Open **Updates** in the dashboard or tray. Automatic updates start **Off**, independently of Windows sign-in. [Upgrade manually once](docs/troubleshooting.md#how-do-i-upgrade) if you’re on 3.7 or earlier.

- **Automatic** · Switch on **Automatic updates** to check GitHub on launch and every 24 hours while the app runs. VRAM Live downloads and verifies newer betas in the background.
- **Manual** · Leave the switch off. Choose **Check now**, review the release notes and select **Download for next launch** when you want the update.

**Ready for next launch?** From 3.10, close games and other GPU tests, then choose **Update and restart**. Only VRAM Live restarts. It stops testing, releases any hold and reopens in the same folder. A fresh scan starts in your card’s default mode when the GPU is idle.

**Still playing?** Leave the update queued. Automatic downloads never force a restart. The update installs when you exit from the tray. **X** only hides the dashboard. On 3.8 or 3.9, exit from the tray and reopen the same `VRAM-Live.exe` once.

Updates rely on this project’s GitHub account. VRAM Live checks the download against published checksums. The beta is unsigned. Your reports stay local. [What gets checked and shared](docs/how-it-works.md#how-updates-work) · [Cancel or troubleshoot an update](docs/troubleshooting.md#how-do-i-cancel-an-update)

## Could bad VRAM be causing my game crashes?

Graphics artifacts, DirectX device errors such as `0x887A0005` or `0x887A0006`, and driver resets can have several causes. This test checks one possibility. If the same buffer fails on multiple sweeps, the error count can grow without an equal number of distinct faults. [Troubleshoot game crashes and OCCT errors](docs/troubleshooting.md#how-do-i-test-vram-for-gpu-artifacts-or-crashing-games).

## Check the download

<details>
<summary>Verify the Windows ZIP in PowerShell</summary>

Open PowerShell in the folder containing the ZIP and run this command.

```powershell
Get-FileHash -Algorithm SHA256 .\VRAM-Live311-windows-amd64.zip
```

Compare the result with the ZIP line in the [3.11 beta 3 checksums](https://github.com/willnewcombe/vram-live/blob/v3.11.0-beta.3/release/SHA256SUMS), ignoring capitalisation. If it differs, do not run the file. A matching hash checks file contents. The app has no publisher signature.

</details>

## Share a result or get help

Tried the beta? [Share a GPU compatibility result](https://github.com/willnewcombe/vram-live/issues/new?template=card_report.md) to help track which cards people have used. Just the card model, software versions and the result are useful.

[Report a problem](https://github.com/willnewcombe/vram-live/issues/new/choose) with the status text, app version and what you were doing. A plain description is enough. **Keep reports, ZIPs, logs and personal details private.** No need to reproduce a crash.

- [Troubleshooting](docs/troubleshooting.md) covers DirectX crashes, heat, OCCT, upgrades, sleep and reports.
- [How it works](docs/how-it-works.md) explains the CUDA memory test, both ways of holding memory and their limits.
- [Contributing](CONTRIBUTING.md) includes a [map of the code](CONTRIBUTING.md#repository-map), build commands and tests.
- [What's new](CHANGELOG.md) · [All releases](https://github.com/willnewcombe/vram-live/releases) · [Plain-text guide](llms.txt) · [Release metadata](release/vram-live.json)

## Licence

VRAM Live is [MIT licensed](LICENSE). Keep the copyright and licence notice with copies of the software. The included Go runtime has its [own notice](release/GO-LICENSE.txt).
