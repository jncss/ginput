//go:build !linux && !darwin && !netbsd && !openbsd

package ginput

import "time"

// inputReady does not wait on the other systems: an Escape at the end of the
// input is always the key. On Windows, the console gives whole sequences.
func inputReady(int, time.Duration) bool { return false }
