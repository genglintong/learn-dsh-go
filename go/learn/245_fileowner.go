package learn

type UploadOwner struct {
	Root, Header, Variant string
	Epoch                 int
}

func ShareUpload(old, next UploadOwner) bool {
	if old.Root == "" || old.Header == "" || old.Variant == "" || old.Epoch <= 0 {
		return false
	}
	return old == next
}
