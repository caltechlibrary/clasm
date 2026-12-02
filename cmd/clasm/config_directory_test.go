package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestBinary_DirectoryAtConfigPathIsNotFatal runs the real binary with
// -config pointing at a directory, as an older installer left at ~/.clasm.
// It must not die with "is a directory" (the 2026-11-18 datawork outage); it
// says so once on stderr and carries on with the defaults. It stops at the
// first AWS call, which is why the run is bounded and the check is on the
// text only.
func TestBinary_DirectoryAtConfigPathIsNotFatal(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "clasm")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	cfgDir := filepath.Join(tmp, ".clasm")
	if err := os.Mkdir(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-config", cfgDir, "configuration", "show-current-config")
	cmd.Env = append(os.Environ(), "HOME="+tmp, "AWS_EC2_METADATA_DISABLED=true")
	cmd.Stdin = strings.NewReader("")
	out, _ := cmd.CombinedOutput() // the exit status depends on AWS credentials here
	text := string(out)

	if strings.Contains(text, "is a directory") && strings.Contains(text, "reading ") {
		t.Errorf("the binary still dies on a directory at the config path:\n%s", text)
	}
	if !strings.Contains(text, "rmdir") {
		t.Errorf("no warning telling the user to rmdir the directory:\n%s", text)
	}
}
