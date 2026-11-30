package partials

const (
	StaleUpdateDetail      = "The update failed. Data on screen may be from the previous update."
	UnconfirmedWriteDetail = "The change may have gone through. Check the current state before trying again."
)

func ActiveClass(base string, active bool) string {
	if active {
		return base + " active"
	}

	return base
}

func IsObjectsPage(active string) bool {
	return active == "objects"
}
