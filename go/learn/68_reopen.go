package learn

type SearchReceipt struct {
	Accepted       bool
	Page, Complete string
	Cut            bool
}

func FinishPage(r SearchReceipt, save func(string) (string, bool)) string {
	if !r.Accepted {
		return "blocked"
	}
	if !r.Cut {
		return r.Page
	}
	if path, ok := save(r.Complete); ok {
		return r.Page + "\nread " + path
	}
	return r.Page + "\nnarrow search"
}
