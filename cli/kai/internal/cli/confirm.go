package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// confirmWrite asks the user to approve writing to one or more on-disk paths.
// Behavior:
//   - yes == true: skip the prompt and return nil.
//   - stdin is a terminal: print the path list and require an explicit "y" /
//     "yes" response. Anything else (including empty Enter) aborts.
//   - stdin is not a terminal (CI, scripts, piped input): refuse to prompt and
//     return an error directing the caller to pass --yes.
//
// We do not pull in golang.org/x/term to detect tty: a fstat on /dev/stdin is
// enough and avoids the new dependency.
func confirmWrite(action string, paths []string, yes bool) error {
	if yes {
		return nil
	}
	if len(paths) == 0 {
		return nil
	}
	fmt.Printf("kai will %s the following:\n", action)
	for _, p := range paths {
		fmt.Printf("  %s\n", p)
	}
	if !stdinIsTerminal() {
		return errors.New("non-interactive shell: pass --yes to confirm")
	}
	fmt.Print("Proceed? [y/N]: ")
	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		return errors.New("aborted")
	}
	reply := strings.ToLower(strings.TrimSpace(scanner.Text()))
	if reply != "y" && reply != "yes" {
		return errors.New("aborted by user")
	}
	return nil
}

// stdinIsTerminal is a package-level var so tests can stub it. Production
// callers leave it pointing at the default fstat-based detector.
var stdinIsTerminal = func() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
