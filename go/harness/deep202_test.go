package harness

import (
	"testing"
)

func TestDeep202Settlement(t *testing.T) {
	snapshot := UsageCheckpoint{
		Totals: SessionTokenUsage{UncachedInputTokens: 17},
		Last:   &UsageAttemptCheckpoint{Turn: 1, Step: 2, Buckets: SessionTokenUsage{UncachedInputTokens: 7}},
	}
	a, b := snapshot.Projection(), snapshot.Projection()
	snapshot.Last.Buckets.UncachedInputTokens = 13
	sample := TurnUsageEvent{Type: "assistant/message", Data: []byte(`{"turn":1,"step":2,"usage":{"inputTokens":8,"outputTokens":0}}`)}
	if err := a.Apply(sample); err != nil || a.Totals().UncachedInputTokens != 18 {
		t.Fatal("原尝试的七个输入改为八个")
	}
	if err := b.Apply(TurnUsageEvent{Type: "llm/retry-started", Data: []byte(`{"turn":1,"step":2}`)}); err != nil {
		t.Fatal(err)
	}
	if err := b.Apply(sample); err != nil || b.Totals().UncachedInputTokens != 25 {
		t.Fatal("新尝试不能冲销旧费用")
	}
	saved := a.Checkpoint()
	saved.Last.Buckets.UncachedInputTokens = 0
	if a.Checkpoint().Last.Buckets.UncachedInputTokens != 8 {
		t.Fatal("交出的检查点不能改写会话")
	}
}
