package learn

// StoreCodec 只认协议里固定的目录引用。表达式是输入文本，永远不求值。
func StoreCodec(id, root, codec string) (string, bool) {
	if id != "sessions" && id != "session-persistence-jsonl" {
		return "", false
	}
	if root != "dshHomePath('sessions')" {
		return "", false
	}
	switch codec {
	case "none", "zstd":
		return codec, true
	}
	return "", false
}
