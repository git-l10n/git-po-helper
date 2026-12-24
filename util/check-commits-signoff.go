package util

func (v *commitLog) trailerStart() int {
	for i := len(v.Msg) - 1; i > 0; i-- {
		if v.Msg[i] == "" {
			return i + 1
		}
	}
	return 1
}
