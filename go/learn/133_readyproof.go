package learn

type PowerEvidence struct {
	Sent, NativePrompt, Raw, Marked, Complete, Owner, Quiet bool
}

func PowerInput(e PowerEvidence) string {
	if !e.Sent {
		if e.NativePrompt && e.Raw {
			return "bootstrap"
		}
		return "wait"
	}
	if e.Marked && e.Complete && e.Owner && e.Quiet {
		return "ready"
	}
	return "wait"
}
