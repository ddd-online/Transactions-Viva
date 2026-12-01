package desktop

import "testing"

// TestInstanceNameSeparatesTheDevelopmentConfiguration: a dev run reads another
// configuration and may point at another workspace, so it must not take the
// installed application's window.
func TestInstanceNameSeparatesTheDevelopmentConfiguration(t *testing.T) {
	production, development := instanceName(false), instanceName(true)
	if production == development {
		t.Fatalf("both configurations use the instance name %q", production)
	}
	if production == "" || development == "" {
		t.Fatalf("instance names are %q and %q", production, development)
	}
}
