package learn

import "errors"

// FinishSwap 在发布这一步已经完成后调用。occupied 延迟查询，
// 以便看到发布期间另一位写入者刚刚放到目标位置的新目录。
func FinishSwap(moved bool, publish error, occupied func() bool, restore func() error) error {
	if publish == nil {
		return nil
	}
	if !moved || occupied() {
		return publish
	}
	return errors.Join(publish, restore())
}
