# VRAM Live 3.13 status guide

[Setup and download](../README.md#first-run) · [Troubleshooting](troubleshooting.md) · [How the test works](how-it-works.md)

Click the tray icon beside the Windows clock to see **Overview**. Press **F1** for the in-app guide. Press **Esc** there to return. Use the current heading for your next step. The report is a snapshot.

- **[Learn & hold](#learn-and-hold)** starts automatically on eligible desktop RTX 30 and 40 series cards except the 24 GB RTX 3090 Ti. It looks for a repeatable pattern on your own card.
- **[Scan only](#scan-only)** is a one-round test you can select on those cards. It releases all test memory.
- **[Experimental hold](#experimental-hold)** runs by default on the 24 GB RTX 3090 Ti. It checks a specific pattern seen on one card.
- **[Heat pause](troubleshooting.md#what-is-a-heat-pause)** keeps the memory reserved while it cools. It can occur during either active hold.
- **[Updates](#updates)** shows whether a newer version of VRAM Live is available. Check **Overview** for the status of your VRAM.

## How long will the scan take?

**Overall progress** covers the whole scan. Hover over the tray icon to check progress while the window is hidden. **Estimating time** means the app is gathering timings. A message like **About 2 min left** can change. Keep games closed through **Final checks** and wait for the result. [How the estimate works](troubleshooting.md#how-long-until-i-can-play)

For a hold, **Preparing the scan** checks the test setup. **Find errors** includes **Reserving memory** if a pattern matches. **Test fresh VRAM** checks the new sample, then **Check hold** tests the reserved buffers on their own.

**Notify when ready** on Overview or in the tray requests one silent notification if this hold scan reaches teal. Choose **Cancel notification** to turn it off. Windows may hide notifications. Check the current result before launching a game.

**Waking up** counts down 12 seconds to the first GPU check. Sleep ended the previous hold. **Time to result** estimates the remaining delay, quiet readings and scan together using up to five recent completed scans on this PC for the same GPU model, memory size and mode. A busy reading hides that estimate until the GPU settles. To keep the dashboard hidden during these rescans, turn off **Controls → Show dashboard after wake**. [Wake behaviour](troubleshooting.md#does-the-hold-survive-sleep-or-closing-the-window)

<img src="progress.png" width="524" alt="Example scan at 71% overall. Testing fresh memory is step two of three, with about 35 seconds left and a Notify when ready button.">

*Example with simulated readings. The bar accounts for the longer early sweeps in each round.*

## Reading a live hold

**Held check** is the age of the latest completed check of the reserved buffers. **Fresh follow-up** shows the age and size of the most recent successful extra sample outside them. “None yet” means there has been no successful follow-up since initial verification. **Waiting for idle** keeps a missed check pending. A small clean sample cannot guarantee that a game will run reliably.

In the original 3090 Ti mode, choose **Faults by °C** above the buffer map. Each row shows how many quick checks saw extra faults out of all quick checks in that temperature band. **No checks** means there is no evidence for that row. Choose **Buffer map** to switch back. Temperatures refer to the GPU core. Neither view changes testing.

## Before a scan

An **Automatic retry** starts a new scan when the desktop and GPU are quiet. No hold survives the interruption. **Pause** cancels the retry. [When does VRAM Live retry?](troubleshooting.md#why-did-the-scan-restart)

| Heading | What to do |
| --- | --- |
| **GPU is busy** | Keep games and GPU tests closed. There’s enough free VRAM. Wait for GPU use to drop below 25%. |
| **More VRAM needed** | Close apps using the GPU. The dashboard shows how many more MiB it needs. |
| **GPU and VRAM busy** | Close games and GPU tests to free the amount shown and let GPU use drop below 25%. |
| **Waiting for the desktop** | Return to the desktop. Close fullscreen apps or presentations. |
| **GPU settling** | Keep games closed. The scan starts after four quiet readings over about six seconds. A busy reading resets the count. |

## Scan only

On a supported card other than the 3090 Ti, select **Scan only** in Controls or from the tray while learning. This releases any hold and pauses. Choose **Resume scan** for a one-off test. Exit and reopen the app to restore automatic learning.

| Heading | What to do |
| --- | --- |
| **Waiting for an idle GPU** | Close games, benchmarks and fullscreen apps. Keep cooling clear. [Still waiting?](troubleshooting.md#why-is-it-stuck-on-waiting-for-an-idle-gpu) |
| **Scanning memory** | Wait for one round of 68 sweeps. Keep other GPU apps closed. **Pause** cancels the scan. |
| **No errors observed** · Blue | This test finished. Open **View report** to see how much memory it checked. A clean sample cannot rule out intermittent faults or explain a game crash. |
| **Errors detected** · Red | The app read a different value from what it wrote. Stop GPU work. Check **View report** for the test result. [What do the counts mean?](troubleshooting.md#what-do-the-error-counts-mean) |
| **Scan stopped** · Red | The scan couldn't complete. Read the reason on **Overview** and check the report if available. A stopped scan gives no all-clear. |
| **Near temperature limit** · Amber | Stop GPU work and let the card cool. The app stops testing at 80 °C core or 96 °C memory when available. |
| **Scan paused** or **Waiting for wake** | After waking, start a fresh scan manually if you need one. |

**There is no teal result in Scan only.** When the test ends it frees its memory. You can exit via **Controls → Exit VRAM Live**. If **Errors detected** appears, you can choose the separate **Learn & hold** experiment below. Scan only never sets up automatic startup or a wake scan.

## Learn and hold

Close games and other GPU tests. **Most cards start here automatically.** You can also choose **Learn & hold** in Controls or from the tray after a qualifying result. This releases any current hold and starts a fresh test.

- **After Scan only**, the option also appears on **Overview** when you see **Errors detected**.
- **On the 3090 Ti**, learning is available after a failed pattern selection with observed errors, a **Shifted hold**, an **Expanded hold**, a **Partial match** or **Both patterns matched**. You can keep a working hold without trying learning.
- If a scan was clean or incomplete, the GPU overheated or a fresh sample failed, check the report. Learning cannot turn that result into a hold.

| Heading | What to do |
| --- | --- |
| **Learning your pattern** · Blue | Keep games closed. The app is looking for areas that keep returning bad data. |
| **No errors observed** · Blue | On eligible cards other than the RTX 3090 Ti, a clean discovery ends the test. No memory stays reserved. Intermittent faults can still occur. |
| **Testing fresh memory** · Blue | The app tests new allocations alongside the buffers it reserved. Keep games closed. |
| **Checking the hold** · Blue | The app checks the reserved buffers on their own. Wait for the result. |
| **Learned hold active** · Teal | You can try a game cautiously. Keep the tray app running. The suspect areas repeated their errors in two checks and the fresh sample was clean. Windows can still move memory. |
| **Near temperature limit** · Amber | Stop GPU work. Initial testing still stops at 80 °C core or 96 °C memory. |
| **Heat pause** · Amber | The memory stays reserved at 80 °C core. Keep VRAM Live open and let the card cool. |
| **Heat recheck** · Amber | The app is checking the reserved buffers again. Wait for teal. [Cooling and stop conditions](troubleshooting.md#what-is-a-heat-pause) |
| **No valid hold** · Red | Stop GPU work. Read the reason on **Overview** and check **View report** if available. [Why did learning stop?](troubleshooting.md#why-did-learning-stop) |

**Stop on any glitch, driver reset, amber or red warning.** Learning has no partial match. The app releases a learned hold if the pattern no longer matches, fresh memory fails or monitoring reaches 85 °C core or 96 °C memory.

**Pause & release** ends the hold. **Rescan when idle** starts learning again from scratch. Sleep discards the hold. An active learned hold starts learning again on a detected wake when idle. If the scan was interrupted, paused manually or failed, start again manually after checking the reason. Check the new result before playing.

**Controls → Scan only** switches other cards to a one-off test. On a 3090 Ti, **Controls → Return to default** restores the original mode. Both release memory and pause until you choose **Resume scan**. Learning does not change sign-in settings and has no 60-minute check.

**Selected buffers** shows the suspect buffers and the reserve around them. A single affected buffer on an RTX 4060 usually means 272 MiB held. The [size depends on the pattern and the sample](how-it-works.md#what-counts-as-a-pattern). A larger reservation does not make a result more reliable.

## Experimental hold

The following headings cover the original **RTX 3090 Ti 24 GB** mode.

**Can I play?** Only consider it when **Overview** shows a teal **Partial match** or **Both patterns matched**. Keep VRAM Live running. Stop if you see a glitch, a driver reset or an amber or red warning. Even teal cannot guarantee a stable game.

### Blue · Wait with games closed

| Heading | What's happening | Next step |
| --- | --- | --- |
| **Scan pending** | The app is preparing a scan or waiting for current readings. | Keep games and GPU tests closed. |
| **Waiting for an idle GPU** | It needs enough free memory, low GPU use and no detected fullscreen app. | Close games, OCCT and fullscreen video. [Still waiting?](troubleshooting.md#why-is-it-stuck-on-waiting-for-an-idle-gpu) |
| **Looking for errors** | The first round looks for a repeatable pattern. | Wait for **Reserving memory** or a stop reason. |
| **Testing fresh memory** | The second round tests fresh allocations alongside the reserved buffers. | Follow **Overall progress**. |
| **Checking the hold** | The app checks the reserved buffers on their own. | Wait for the result. This is part of the normal scan. |
| **Checking this hold** | The optional 60-minute check is running. **Finishing round** means the hour has passed and the last check is still running. | Leave the GPU free. Pausing releases the hold. |

### Teal · Try cautiously

| Heading | What's confirmed | What remains uncertain |
| --- | --- | --- |
| **Partial match** | The main pattern repeated. The app reserved the predicted second region too. | The two checks didn't confirm the same error in that second region. |
| **Both patterns matched** | The main pattern repeated and both checks saw an error in the same small region of the second group. | Windows or the driver may move the memory later. |

Both states keep 2 GiB allocated, plus overhead. You can close the dashboard with **X**. Leave the tray app running. **Rescan when idle** immediately gives up this hold. In 3.2 the partial result was amber and called **Second pattern uncertain**. Use the guide for your version.

### Amber · Stop games and other GPU work

| Heading | What it means | Next step |
| --- | --- | --- |
| **Near temperature limit** | The GPU core reached 78 °C or the memory reached 92 °C. | Let the card cool. Scans and the 60-minute check still stop at 80 °C core or 96 °C memory. |
| **Heat pause** | At 80 °C core during monitoring, testing pauses and the full selection stays reserved. Temperature checks continue. | Stop GPU work. Leave the app open. At 85 °C core or 96 °C memory the hold ends. |
| **Heat recheck** | The app checks the held buffers after 30 seconds at or below 75 °C core and below 92 °C memory when available. | Wait for a new status. Earlier faults can keep the session amber. [Why is it still paused?](troubleshooting.md#what-is-a-heat-pause) |
| **Main pattern changed** | A check couldn't confirm enough of the original errors. | Leave GPU apps closed while the app checks again. Look for a new status. |
| **New errors inside hold** | The app saw unexpected errors inside its reserved buffers. | Leave VRAM Live running and the GPU idle for a recheck. Review the report. |
| **Shifted hold** | A repeated error beyond the usual range made the app select a different group of 128 buffers. | Open **View report**. Check **Discovery summary** for the range, then **Verification pairs** for repeat counts. This is a diagnostic result. |
| **Expanded hold** | A shift needed more than 2 GiB. The app reserved the smallest fitting range, up to 2.5 GiB. | Keep games closed. Check **Discovery summary** for the extra amount and **Fresh memory** for the checks. This hold stays unverified. |

**Extra errors keep the session unverified.** Even if a later check finds no errors in fresh memory, a shifted, expanded or otherwise unverified hold stays amber while active. A second group that was merely *unconfirmed* is different from an *unexpected* error. That is why a partial match can be teal.

### Red · No active hold

| Heading | Next step |
| --- | --- |
| **Hold released** | Close other GPU apps, exit fullscreen and let the PC sit untouched. After an eligible heat stop, one fresh scan can begin once the card is cool and idle. [Cooldown requirements](troubleshooting.md#what-happens-after-a-heat-stop) |
| **No valid hold** | Read the sentence beneath the heading. Open **View report** if available. Check **Controls** for the last heat stop. |

Common reasons for **No valid hold** include the following.

- **No matching pattern.** The scan couldn't reproduce this particular pattern. A previous OCCT error still matters. If the scan found errors, check whether [Learn & hold](#learn-and-hold) is available.
- **Errors outside the planned range.** The selection rules couldn't fit the evidence and both margins within the 2.5 GiB maximum or the tested sample, or an isolated error didn't qualify for a shift. A chunk number counts allocations within this scan. It cannot identify a damaged chip.
- **Fresh memory error.** Memory allocated separately from the hold returned a wrong value. Stop GPU work and inspect **Fresh memory** in the report.
- **Sensor or device error.** Check the [hardware requirements](../README.md#will-it-work-on-my-pc) and the specific message. A memory sensor that was never available shows **N/A**. Losing a previously available reading stops the check.

Avoid repeatedly rescanning just to get teal. Keep important data backed up and avoid critical work on a faulty card.

### Grey · Monitoring is off

- **Paused** means the memory is released. Choose **Resume scan** when ready. A manual pause survives sleep.
- **Waiting for wake** means the session was suspended. A detected wake starts fresh checks when idle unless you paused manually. Check **Overview** again before playing.

## If the status changed mid-game

Close the game if the app warned or the graphics glitched. Check **Controls → Open results folder**, choose the folder for the time you played and open `Report.html`. A new scan gets its own folder. In the original 3090 Ti mode, the session history lets you compare temperature rises with errors. Check **Where extra faults appeared during monitoring** for repeated errors in the same buffer. The report counts the completed checks in each temperature band, including quiet checks. Timing alone cannot explain the crash.

Automatic alerts leave your game in focus. Windows may hide them. VRAM Live cannot stop a game for you. [What to share in a public issue](troubleshooting.md#where-are-my-logs-and-what-should-i-share)

## Game journal

Right-click the tray icon and choose **Open game journal** to record play time, crashes and glitches by hand. For a shareable summary of a scan, open **View report → Game journal & compatibility** in the local results folder. Check the text before copying. Nothing posts automatically. [Privacy and backups](how-it-works.md#game-journal)

## Updates

Open **Updates** in the dashboard or from the tray menu. [Upgrading an older version?](troubleshooting.md#how-do-i-upgrade) **Automatic updates** start Off. Choose **Check now** for a one-time check.

| Heading | What to do |
| --- | --- |
| **Update status** | Versions 3.8 to 3.11 update to 3.12 first. Check again after restarting to get 3.13. Look for `v3.13.0` in the top corner. Choose **Check now** to look for a newer version. |
| **Checking for updates** or **Downloading update** | Keep the app open. Your VRAM scan or hold continues. |
| **New version available** | Read **Release notes**. To get the update manually, choose **Download for next launch**. |
| **Ready for next launch** | Close games and choose **Update and restart** to install now. Still playing? Leave it queued for installation on exit. **X** only hides the dashboard. |
| **Restarting VRAM Live** | Leave games closed while the app stops testing and releases any hold. Check **Updates → Installed** when it reopens. |
| **Update problem** | Check the reason shown. Your VRAM status is still on **Overview**. [Troubleshoot the update](troubleshooting.md#why-didnt-my-update-install) |

Only VRAM Live restarts. A fresh default scan starts when idle. Automatic downloads never force a restart. [Cancel an update](troubleshooting.md#how-do-i-cancel-an-update)
