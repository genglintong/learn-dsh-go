package learn

import (
	"testing"
)

func Test193Cell(t *testing.T) {
	if !HasCheckpointCell(0, -1, true) || !HasCheckpointCell(1, 0, true) {
		t.Fatal("允许初始行和已读过第一条的行")
	}
	if HasCheckpointCell(-1, 1, true) || HasCheckpointCell(3, -2, true) || HasCheckpointCell(3, 1, false) {
		t.Fatal("检查版本、进度和值的存在性")
	}
}
