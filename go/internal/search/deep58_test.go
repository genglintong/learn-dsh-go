package search

import "testing"

func TestDeep58DrainBothPipes(t *testing.T) {
	for _, tail := range []bool{false, true} {
		var stream capture
		stream.limit, stream.tail = 5, tail
		var all string
		for _, part := range []string{"a", "bcde", "fg", "hijklmn", "op", "", "q"} {
			all += part
			n, err := stream.Write([]byte(part))
			if err != nil || n != len(part) {
				t.Fatalf("没有消费整块 %d/%d %v", n, len(part), err)
			}
			want := all[:min(len(all), 5)]
			if tail {
				want = all[max(0, len(all)-5):]
			}
			t.Logf("tail=%v 写入 %q → 保留 %q，丢过字节 %v", tail, part, stream.data, stream.lossy)
			if string(stream.data) != want || stream.lossy != (len(all) > 5) {
				t.Errorf("want %q", want)
			}
		}
	}
}
