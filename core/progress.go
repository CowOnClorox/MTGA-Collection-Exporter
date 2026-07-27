package core

func reportProgress(fn func(Progress), progress Progress) {
	if fn != nil {
		fn(progress)
	}
}
