package learn

func ExportResponse(method string, valid, exists, readError bool) (int, bool) {
	body := method != "HEAD"
	if !valid {
		return 400, body
	}
	if readError {
		return 500, body
	}
	if !exists {
		return 404, body
	}
	return 200, body
}
