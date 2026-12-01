//go:build windows

package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestSecondLaunchAsksTheRunningWindowToComeForward: the first claim takes the
// name, a second one loses it and asks the holder to show its window, and every
// later launch asks again instead of being swallowed.
func TestSecondLaunchAsksTheRunningWindowToComeForward(t *testing.T) {
	name := fmt.Sprintf("%s-%d", t.Name(), os.Getpid())
	if !claimInstance(name) {
		t.Fatal("the first claim lost a free name")
	}
	t.Cleanup(releaseInstance)

	raised := make(chan struct{}, 3)
	listenForLaunch(func() { raised <- struct{}{} })

	for launch := 1; launch <= 2; launch++ {
		if claimInstance(name) {
			t.Fatalf("launch %d took a name an instance already holds", launch)
		}
		select {
		case <-raised:
		case <-time.After(2 * time.Second):
			t.Fatalf("launch %d never asked the running instance to come forward", launch)
		}
	}
}

// TestReleaseFreesTheName: the window gives the name back when the application
// exits, so the next launch claims it and opens its own window.
func TestReleaseFreesTheName(t *testing.T) {
	name := fmt.Sprintf("%s-%d", t.Name(), os.Getpid())
	if !claimInstance(name) {
		t.Fatal("the first claim lost a free name")
	}
	releaseInstance()
	if !claimInstance(name) {
		t.Fatal("the name stayed taken after the instance released it")
	}
	t.Cleanup(releaseInstance)
}

// TestSecondProcessLosesTheName runs the claim in a second process: the marker
// is a Windows object, and a second launch of the application is a second
// process, not a second call.
func TestSecondProcessLosesTheName(t *testing.T) {
	name := fmt.Sprintf("%s-%d", t.Name(), os.Getpid())
	if !claimInstance(name) {
		t.Fatal("the first claim lost a free name")
	}
	t.Cleanup(releaseInstance)

	run := func() (int, string) {
		command := exec.Command(os.Args[0], "-test.run=TestInstanceHelperProcess")
		command.Env = append(os.Environ(), "INSTANCE_HELPER=1", "INSTANCE_NAME="+name)
		out, err := command.CombinedOutput()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), string(out)
		}
		if err != nil {
			t.Fatalf("the second process did not run: %v", err)
		}
		return 0, string(out)
	}
	if code, out := run(); code != 3 {
		t.Fatalf("a second process took a name in use (exit %d, output=%s)", code, out)
	}
	// Once the window gives the name back, the next launch claims it and opens
	// its own window instead of being turned away.
	releaseInstance()
	if code, out := run(); code != 0 {
		t.Fatalf("a launch after the name was released was refused (exit %d, output=%s)", code, out)
	}
}

// TestInstanceHelperProcess is the second process of the test above: it reports
// through its exit code whether it could take the name.
func TestInstanceHelperProcess(t *testing.T) {
	if os.Getenv("INSTANCE_HELPER") != "1" {
		return
	}
	if claimInstance(os.Getenv("INSTANCE_NAME")) {
		os.Exit(0)
	}
	os.Exit(3)
}
