package learn

type ResultPlan struct {
	Action     string
	BodyBudget int
}

// save returns the actual locator notice and whether the write succeeded.
// The writer is a function here so tests can count calls without any IO.
func PlanNotice(tool, body string, cap int, save func() (string, bool)) ResultPlan {
	if tool == "read" || MeasureText(body).Tokens <= cap {
		return ResultPlan{Action: "inline"}
	}
	notice, ok := save()
	if !ok || MeasureText(notice).Tokens > cap {
		return ResultPlan{Action: "inline"}
	}
	reserve := MeasureText("\n\n[...]\n\n").Tokens + MeasureText("\n\n"+notice).Tokens
	left := cap - reserve
	if (left+1)/2 < 5 {
		return ResultPlan{Action: "notice"}
	}
	return ResultPlan{"ends", left}
}
