//go:build windows

package desktop

import (
	"errors"
	"sync"

	"golang.org/x/sys/windows"
)

// One window per user session. Two copies of the application would be two
// writers of one workspace, so a second launch brings the running window
// forward and exits instead of opening its own. The marker is one named event:
// its existence says an instance is running, and setting it asks that instance
// to show its window. Windows destroys the object with the last handle, so a
// crash leaves nothing behind.
var (
	instanceMu    sync.Mutex
	instanceEvent windows.Handle
	instanceShow  func()
)

// The process the user just launched is the one Windows lets set the foreground
// window; without handing that right on, the running instance may restore its
// window behind the one the user was in.
var allowSetForegroundWindow = windows.NewLazySystemDLL("user32.dll").
	NewProc("AllowSetForegroundWindow")

// asfwAny lets any process take the foreground, until the next foreground change.
const asfwAny = 0xFFFFFFFF

// claimInstance takes the session's instance name for this process. It reports
// false when another process holds the name, after asking that process to come
// forward; the caller then exits without opening a window.
func claimInstance(name string) bool {
	event, err := windows.CreateEvent(nil, 0, 0, windows.StringToUTF16Ptr(name))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		// The running instance owns this event: ask it to show itself.
		if event != 0 {
			allowSetForegroundWindow.Call(asfwAny)
			_ = windows.SetEvent(event)
			_ = windows.CloseHandle(event)
		}
		return false
	}
	if err != nil || event == 0 {
		// Without the marker the application still starts; it just cannot tell
		// a second launch from the first.
		return true
	}
	instanceEvent = event
	return true
}

// listenForLaunch registers what a later launch does here — bring the window
// forward — and waits for those requests for the rest of the process's life.
// A request that arrives before this call is still waiting on the event, so it
// is served as soon as the window exists.
func listenForLaunch(show func()) {
	instanceMu.Lock()
	instanceShow = show
	instanceMu.Unlock()
	if instanceEvent == 0 {
		return
	}
	go func() {
		for {
			if state, _ := windows.WaitForSingleObject(instanceEvent, windows.INFINITE); state != windows.WAIT_OBJECT_0 {
				return
			}
			instanceMu.Lock()
			show := instanceShow
			instanceMu.Unlock()
			if show != nil {
				show()
			}
		}
	}()
}

// releaseInstance gives the name back, so the next launch after this process
// exits starts its own window at once.
func releaseInstance() {
	if instanceEvent != 0 {
		_ = windows.CloseHandle(instanceEvent)
		instanceEvent = 0
	}
}
