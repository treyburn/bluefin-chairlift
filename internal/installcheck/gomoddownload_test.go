package installcheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// scripts/go-mod-download.sh wraps `go mod download` in a bounded retry. The
// Makefile's deps target and .goreleaser.yaml's first before hook prime
// through it, because release jobs start with an empty module cache
// (actions/setup-go `cache: false`) and one proxy stream reset failed the
// v26.12.3 gate before the build started (#775).
func TestGoModDownloadScriptRetriesTransientFailures(t *testing.T) {
	script := filepath.Join(RepoRoot(), "scripts", "go-mod-download.sh")
	fakeGoBody := `#!/usr/bin/env bash
set -euo pipefail
n=$(cat "$FAKE_GO_COUNTER" 2>/dev/null || echo 0)
n=$((n + 1))
printf '%s' "$n" > "$FAKE_GO_COUNTER"
if (( n < FAKE_GO_SUCCEED_ON )); then
	echo "proxy.golang.org: stream error: stream ID 11; INTERNAL_ERROR" >&2
	exit 1
fi
`
	for _, tc := range []struct {
		name       string
		succeedOn  int
		wantCalls  int
		wantErr    bool
		goOverride bool
	}{
		{name: "first attempt succeeds", succeedOn: 1, wantCalls: 1},
		{name: "retries a transient failure", succeedOn: 3, wantCalls: 3},
		{name: "stops at the attempt budget", succeedOn: 4, wantCalls: 3, wantErr: true},
		{name: "honors the GO override", succeedOn: 1, wantCalls: 1, goOverride: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			counter := filepath.Join(dir, "calls")
			fakeGo := filepath.Join(dir, "go")
			if err := os.WriteFile(fakeGo, []byte(fakeGoBody), 0o755); err != nil {
				t.Fatal(err)
			}

			env := []string{
				"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"),
				"GO_MOD_DOWNLOAD_ATTEMPTS=3",
				"GO_MOD_DOWNLOAD_DELAY=0",
				"FAKE_GO_COUNTER=" + counter,
				"FAKE_GO_SUCCEED_ON=" + strconv.Itoa(tc.succeedOn),
			}
			if tc.goOverride {
				// Makefile passes its resolved Go path, which may not be the
				// `go` first on PATH.
				env[0] = "PATH=/usr/bin:/bin"
				env = append(env, "GO="+fakeGo)
			}
			cmd := exec.Command("bash", script)
			cmd.Env = append(os.Environ(), env...)
			out, err := cmd.CombinedOutput()
			if tc.wantErr && err == nil {
				t.Fatalf("script succeeded, want failure after %d attempts\n%s", tc.wantCalls, out)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("script failed: %v\n%s", err, out)
			}

			data, err := os.ReadFile(counter)
			if err != nil {
				t.Fatalf("read attempt counter: %v", err)
			}
			calls, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				t.Fatalf("parse attempt counter %q: %v", data, err)
			}
			if calls != tc.wantCalls {
				t.Errorf("go invoked %d times, want %d", calls, tc.wantCalls)
			}
		})
	}
}
