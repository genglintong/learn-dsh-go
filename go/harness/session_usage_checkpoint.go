package harness

// UsageCheckpoint keeps the last charged attempt as well as the totals.
// Another settlement for the same step must replace that exact contribution.
type UsageCheckpoint struct {
	Totals SessionTokenUsage       `json:"totals"`
	Last   *UsageAttemptCheckpoint `json:"last"`
}
type UsageAttemptCheckpoint struct {
	Turn    int64             `json:"turn"`
	Step    int64             `json:"step"`
	Buckets SessionTokenUsage `json:"buckets"`
}

func (p SessionUsageProjection) Checkpoint() UsageCheckpoint {
	result := UsageCheckpoint{Totals: p.totals}
	if p.last != nil {
		result.Last = &UsageAttemptCheckpoint{p.last.turn, p.last.step, p.last.buckets}
	}
	return result
}
func (s UsageCheckpoint) Projection() SessionUsageProjection {
	result := SessionUsageProjection{totals: s.Totals}
	if s.Last != nil {
		result.last = &sessionUsageAttempt{s.Last.Turn, s.Last.Step, s.Last.Buckets}
	}
	return result
}
