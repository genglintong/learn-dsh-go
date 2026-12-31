package learn

type LogBirth struct {
	Created   int
	Directory string
	Seeded    bool
}

func SameGeneration(left, right LogBirth) bool {
	if left.Created != right.Created {
		return false
	}
	if left.Directory != right.Directory {
		return false
	}
	return left.Seeded == right.Seeded
}
