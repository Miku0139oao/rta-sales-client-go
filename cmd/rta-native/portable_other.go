//go:build !windows

package main

// dispatchPortableUpdateHelper is a no-op outside Windows; portable
// self-updates are a Windows-only feature.
func dispatchPortableUpdateHelper([]string) (bool, int) {
	return false, 0
}
