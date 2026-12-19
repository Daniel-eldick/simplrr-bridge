package bridge_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const module = "github.com/Daniel-eldick/simplrr-bridge"

// Every non-stdlib dependency must be on this list. A new one bloats the
// download (Lebanon, 1–5 Mbps) and complicates the public-repo extraction.
//
// godbus is not a choice of ours: fyne.io/systray (the one tray library,
// plan task 1.5) imports it on every OS for its Linux notifier, so it is
// linked into the Windows binary but never called there.
var allowed = []string{"golang.org/x/sys/windows", "fyne.io/systray", "github.com/godbus/dbus/v5"}

func TestDependencies_AreStdlibOrAllowlisted(t *testing.T) {
	for _, goos := range []string{"windows", runtime.GOOS} {
		t.Run(goos, func(t *testing.T) {
			cmd := exec.Command(goBinary(), "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "./...")
			cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED=0")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("go list failed: %v\n%s", err, out)
			}
			for _, dep := range strings.Fields(string(out)) {
				if !permitted(dep) {
					t.Errorf("%s build depends on %s, which is not allowlisted", goos, dep)
				}
			}
		})
	}
}

func permitted(dep string) bool {
	if dep == module || strings.HasPrefix(dep, module+"/") {
		return true
	}
	for _, a := range allowed {
		if dep == a || strings.HasPrefix(dep, a+"/") {
			return true
		}
	}
	return false
}

func goBinary() string {
	if p, err := exec.LookPath("go"); err == nil {
		return p
	}
	return filepath.Join(runtime.GOROOT(), "bin", "go")
}
