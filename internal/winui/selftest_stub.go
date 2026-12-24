//go:build !selftest

package winui

// MaybeRunSelfTest is a no-op in normal builds.
func MaybeRunSelfTest() (int, bool) { return 0, false }
