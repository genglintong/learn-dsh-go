package learn

import "io"

// ObserveProcess 返回独立的字节尾部。终端得到完整的新分片，不重放上一次输出。
// 即使终端写入失败，也保留本次读到的尾部供调用者判断。
func ObserveProcess(before, chunk []byte, limit int, live io.Writer) ([]byte, error) {
	remain := max(0, limit-len(chunk))
	tail := append([]byte(nil), before[max(0, len(before)-remain):]...)
	tail = append(tail, chunk[max(0, len(chunk)-max(limit, 0)):]...)
	if live == nil {
		return tail, nil
	}
	n, err := live.Write(chunk)
	if err == nil && n != len(chunk) {
		err = io.ErrShortWrite
	}
	return tail, err
}
