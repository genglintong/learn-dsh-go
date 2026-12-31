package learn

type DeskActivity struct{ Cancel, Wait func() }

func ReleaseDesk(activity *DeskActivity, release func() error) error {
	if activity != nil {
		activity.Cancel()
		activity.Wait()
	}
	return release()
}
