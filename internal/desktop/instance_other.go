//go:build !windows

package desktop

// Other platforms keep the platform's own launch behavior: the Windows build is
// the one this application ships, and it is the one where a second launch would
// open a second window onto the same workspace.
func claimInstance(string) bool { return true }

func listenForLaunch(func()) {}

func releaseInstance() {}
