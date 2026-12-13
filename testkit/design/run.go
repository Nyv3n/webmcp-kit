package design

import "testing"

// Run checks the configured files and reports every finding as a test error, so an app's own test suite
// enforces the design rules: `design.Run(t, cfg)`.
func Run(t *testing.T, cfg Config) {
	t.Helper()
	findings, err := Check(cfg)
	if err != nil {
		t.Fatalf("design check: %v", err)
	}
	for _, f := range findings {
		t.Errorf("%s", f)
	}
}
