package atomicwrite

import (
	"os"
	"strconv"
	"testing"
)

func TestDeep264Holder(t *testing.T) {
	self := strconv.Itoa(os.Getpid()) + "\n"
	for _, record := range []string{"", self, "0\n", "+2147483647\n", "2147483647", "2147483647\n\n", "2147483648\n"} {
		if holderExited(record) {
			t.Fatal("没有可靠退出证据")
		}
	}
	if !holderExited("2147483647\n") {
		t.Fatal("应识别系统确认不存在的进程")
	}
}
