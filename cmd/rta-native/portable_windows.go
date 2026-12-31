//go:build windows

package main

import "github.com/Miku0139oao/rta-sales-client-go/internal/portableupdate"

// dispatchPortableUpdateHelper runs the portable self-update helper when this
// process was started by a committed update, before any UI or app state is
// constructed. It must be the first action in main on Windows.
func dispatchPortableUpdateHelper(args []string) (bool, int) {
	return portableupdate.DispatchHelper(args)
}
