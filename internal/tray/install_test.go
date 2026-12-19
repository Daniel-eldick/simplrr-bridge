package tray

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The simplrr-bridge: link launches the installed copy and nothing else: the
// command is the quoted path with no %1 and no argument, so a page can never
// hand the Bridge input through the link. Spaces in the profile path survive.
func TestProtocolCommand_IsTheQuotedInstalledPathAndPassesNoArguments(t *testing.T) {
	got := ProtocolCommand(`C:\Users\Dekwaneh Grill\AppData\Local\SimplrrBridge\SimplrrBridge.exe`)
	want := `"C:\Users\Dekwaneh Grill\AppData\Local\SimplrrBridge\SimplrrBridge.exe"`
	if got != want {
		t.Fatalf("ProtocolCommand = %s, want %s", got, want)
	}
	if strings.Contains(got, "%") {
		t.Fatalf("ProtocolCommand = %s: must not carry a %%1 or any placeholder", got)
	}
	if !strings.HasSuffix(got, `.exe"`) {
		t.Fatalf("ProtocolCommand = %s: must end at the closing quote, with no argument after it", got)
	}
}

// The Run key value is the installed path, quoted (verify M2), so a profile
// path with spaces still starts the Bridge.
func TestRunValue_IsTheQuotedInstalledPath(t *testing.T) {
	got := RunValue(`C:\Users\Dekwaneh Grill\AppData\Local\SimplrrBridge\SimplrrBridge.exe`)
	want := `"C:\Users\Dekwaneh Grill\AppData\Local\SimplrrBridge\SimplrrBridge.exe"`
	if got != want {
		t.Fatalf("RunValue = %s, want %s", got, want)
	}
}

// First run from Downloads copies into the install folder; the Run key then
// points at the copy, never at Downloads.
func TestEnsureInstalled_CopiesFromDownloads(t *testing.T) {
	root := t.TempDir()
	dl := filepath.Join(root, "Downloads", "SimplrrBridge.exe")
	write(t, dl, "v2")
	dir := filepath.Join(root, "Local", "SimplrrBridge")

	got, err := EnsureInstalled(dl, dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, ExeName); got != want {
		t.Fatalf("installed path = %s, want %s", got, want)
	}
	if read(t, got) != "v2" {
		t.Fatal("installed copy does not match the download")
	}
}

// Running a newer download replaces the older installed copy (the update path).
func TestEnsureInstalled_ReplacesAnOlderCopy(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Local", "SimplrrBridge")
	write(t, filepath.Join(dir, ExeName), "v1")
	dl := filepath.Join(root, "Downloads", "SimplrrBridge (1).exe")
	write(t, dl, "v2")

	got, err := EnsureInstalled(dl, dir)
	if err != nil {
		t.Fatal(err)
	}
	if read(t, got) != "v2" {
		t.Fatalf("installed copy is %q after an update, want v2", read(t, got))
	}
}

// Started from the installed copy itself (autostart at login): nothing to copy.
func TestEnsureInstalled_RunningFromTheInstallFolderIsANoOp(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "SimplrrBridge")
	self := filepath.Join(dir, ExeName)
	write(t, self, "v1")
	got, err := EnsureInstalled(self, dir)
	if err != nil || got != self || read(t, self) != "v1" {
		t.Fatalf("EnsureInstalled(self) = %s, %v", got, err)
	}
}

// A preview (test) Bridge says so on the first line of its tray menu on every PC it runs on,
// so a test build left on a PC is noticed (plan 4.2 (0)/(1)); a release Bridge never does.
func TestStatusTitle_PreviewBuildIsLabelledReleaseIsNot(t *testing.T) {
	cases := []struct {
		paired, preview bool
		want            string
	}{
		{false, false, "Not paired"},
		{true, false, "Ready: paired"},
		{false, true, "TEST BUILD — not for restaurants · Not paired"},
		{true, true, "TEST BUILD — not for restaurants · Ready: paired"},
	}
	for _, c := range cases {
		if got := StatusTitle(c.paired, c.preview); got != c.want {
			t.Fatalf("StatusTitle(paired=%v, preview=%v) = %q, want %q", c.paired, c.preview, got, c.want)
		}
	}
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o700); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
