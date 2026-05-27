package cli

import (
	"strings"
	"testing"
)

func TestConfirmWrite_YesShortCircuits(t *testing.T) {
	// With --yes, confirmWrite must not even try to read stdin.
	if err := confirmWrite("install into", []string{"/tmp/a", "/tmp/b"}, true); err != nil {
		t.Errorf("confirmWrite(yes=true) = %v, want nil", err)
	}
}

func TestConfirmWrite_EmptyPathsShortCircuits(t *testing.T) {
	// No paths to write means nothing to confirm, even without --yes.
	if err := confirmWrite("install into", nil, false); err != nil {
		t.Errorf("confirmWrite(empty paths) = %v, want nil", err)
	}
}

func TestConfirmWrite_NonInteractiveRequiresYes(t *testing.T) {
	// Stub stdinIsTerminal so the test doesn't depend on how `go test` is
	// invoked (it inherits the parent shell's tty on macOS).
	orig := stdinIsTerminal
	stdinIsTerminal = func() bool { return false }
	defer func() { stdinIsTerminal = orig }()

	err := confirmWrite("install into", []string{"/tmp/a"}, false)
	if err == nil {
		t.Fatal("expected non-tty refusal, got nil")
	}
	if !strings.Contains(err.Error(), "--yes") {
		t.Errorf("error %q should mention --yes", err)
	}
}
