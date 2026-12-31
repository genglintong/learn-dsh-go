package learn

type PromptPiece struct{ Name, Text string }

func SectionUpdate(current []PromptPiece, piece PromptPiece, reset, retired bool) []PromptPiece {
	out := []PromptPiece{}
	if !reset {
		out = append(out, current...)
	}
	for i, part := range out {
		if part.Name != piece.Name {
			continue
		}
		if retired {
			return append(out[:i], out[i+1:]...)
		}
		out[i] = piece
		return out
	}
	if !retired {
		out = append(out, piece)
	}
	return out
}
