package learn

// Classifying a call never authorizes its body. Failure to classify means
// the scheduler must run this call alone and let preparation report why.
func ClassifyOffer(current, safe func() bool) (mode string) {
	mode = "exclusive"
	defer func() {
		if recover() != nil {
			mode = "exclusive"
		}
	}()
	if current != nil && current() && safe != nil && safe() {
		mode = "parallel"
	}
	return mode
}
