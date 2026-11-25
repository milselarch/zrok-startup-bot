package tools

func At[T any](s []T, i int) (T, bool) {
	if i < 0 || i >= len(s) {
		var zero T
		return zero, false
	}
	return s[i], true
}

func First[T any](s []T) (T, bool) { return At(s, 0) }
func Last[T any](s []T) (T, bool)  { return At(s, len(s)-1) }

func Clamp[T any](s []T, lo, hi int) []T {
	n := len(s)
	lo = max(0, min(lo, n))
	hi = max(lo, min(hi, n))
	return s[lo:hi]
}
