#!/usr/bin/env bash
# The simulated tray launches isolated workers. Run the long clock-based
# scenarios in separate processes so their real-time waits can overlap.
set -euo pipefail
export VRAM_INTEGRATION=1
pids=()
run_group() {
  go test -count=1 -tags simulation "$@" &
  pids+=("$!")
}
run_group ./internal/...
run_group -skip '^Test(Process|CoolingProcessCanStop|DesktopRetryProcess|ProcessHeatPause|ProcessThermalRecovery)$' ./cmd/...
run_group -run '^Test(Process|CoolingProcessCanStop|DesktopRetryProcess)$' ./cmd/vram-live
run_group -run '^TestProcessHeatPause$' ./cmd/vram-live
run_group -run '^TestProcessThermalRecovery$' ./cmd/vram-live
status=0
for pid in "${pids[@]}"; do
  wait "$pid" || status=1
done
exit "$status"
