package learn

// The two readers share one project. Only the version numbers are
// shared. Each actor records its own reads, as in chapter 29.
type FileDesk struct {
	Versions map[string]int
	Seen     ReadSet
	CanWrite bool
	parent   *FileDesk
}

func (lead *FileDesk) NewWorker(mountWrite bool) *FileDesk {
	return &FileDesk{Versions: lead.Versions, Seen: make(ReadSet), CanWrite: mountWrite, parent: lead}
}

func (s *FileDesk) Observe(path string) { s.Seen[path] = s.Versions[path] }

func (s *FileDesk) EditVersion(path string) string {
	if !s.CanWrite || s.parent != nil && !s.parent.CanWrite {
		return "FS_PERMISSION_DENIED"
	}
	if code := s.Seen.CheckFile(path, s.Versions[path], false); code != "" {
		return code
	}
	s.Versions[path]++
	s.Observe(path)
	return ""
}
