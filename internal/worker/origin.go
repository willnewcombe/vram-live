package worker

// Origin identifies a launch on the worker's private stdin. No user data,
// paths or previous test results are passed to the new process.
type Origin string

const (
	AppLaunch     Origin = "start"
	SignIn        Origin = "automatic"
	Wake          Origin = "wake"
	Manual        Origin = "manual"
	Diagnostic    Origin = "diagnostic"
	DesktopRetry  Origin = "retry"
	HoldRecovery  Origin = "recover"
	Learn         Origin = "learn"
	LearnWake     Origin = "learn-wake"
	Cooling       Origin = "cool"
	CoolingMemory Origin = "cool-memory"
)

func (o Origin) label() string {
	switch o {
	case AppLaunch:
		return "App launch"
	case SignIn:
		return "Windows sign-in"
	case Wake:
		return "Wake"
	case Manual:
		return "Manual rescan or resume"
	case Diagnostic:
		return "Manual scan only"
	case DesktopRetry:
		return "Desktop retry"
	case HoldRecovery:
		return "Monitoring recovery"
	case Learn:
		return "Learn & hold"
	case LearnWake:
		return "Learn & hold after wake"
	case Cooling, CoolingMemory:
		return "Heat recovery"
	}
	return ""
}

func (o Origin) DesktopRetryAllowed() bool {
	return o == AppLaunch || o == SignIn || o == Wake
}

func parseOrigin(line string) (Origin, bool) {
	const prefix = "VRAM3 "
	if len(line) <= len(prefix) || line[:len(prefix)] != prefix || line[len(line)-1] != '\n' {
		return "", false
	}
	o := Origin(line[len(prefix) : len(line)-1])
	return o, o.label() != ""
}
