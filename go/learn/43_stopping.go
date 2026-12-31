package learn

import "dsh-lesson/harness"

// A caller in this exercise already wrote step/end. Only a fresh veto may
// enqueue a reason. The inbox can change during the check, even on acceptance.
func ContinueAfterStop(last bool, pending func() bool, stop func() (bool, string), enqueue func(string) error) (bool, error) {
	if pending() {
		return true, nil
	}
	blocked, reason := stop()
	if blocked {
		if last {
			return false, harness.Code("round_limit")
		}
		if reason == "" {
			reason = "continue: blocked by Stop hook"
		}
		if err := enqueue(reason); err != nil {
			return false, err
		}
	}
	return pending(), nil
}
