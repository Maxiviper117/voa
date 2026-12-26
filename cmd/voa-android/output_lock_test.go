package main

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestOutputLockContract(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Android packaging build host is Linux")
	}
	for _, tool := range []string{"bash", "flock"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	root, err := filepath.Abs("../../tools/android")
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	out := filepath.Join(base, "out")
	if err := os.Mkdir(out, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(out, alias); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(base, "AndroidManifest.xml")
	if err := os.WriteFile(manifest, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	// An existing known-good final file must not be touched by a rejected
	// writer. No SDK tools should run: every tool is deliberately nonexistent.
	apk := filepath.Join(out, "voa-app.apk")
	if err := os.WriteFile(apk, []byte("prior"), 0600); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(root, "output-lock.sh")
	owner := exec.Command("bash", "-c", `set -e; source "$1"; voa_lock_output "$2"; echo ready; read -r line`, "--", lock, out)
	stdout, err := owner.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := owner.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = owner.Process.Kill()
		_ = owner.Wait()
	}()
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("lock owner not ready: %q %v", line, err)
	}
	before, err := os.Stat(filepath.Join(out, ".voa-build.lock"))
	if err != nil {
		t.Fatal(err)
	}
	report := map[string]int{"owner": 1}
	reject := func(name string, args ...string) {
		t.Helper()
		cmd := exec.Command("bash", args...)
		cmd.Env = append(os.Environ(), "ANDROID_NDK_HOME=/unused-ndk", "ANDROID_JAR=/unused-android.jar", "AAPT2=/unused-aapt2", "ZIPALIGN=/unused-zipalign", "APKSIGNER_JAR=/unused-apksigner.jar", "D8_JAR=/unused-d8.jar")
		output, err := cmd.CombinedOutput()
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() != 75 || !strings.Contains(string(output), "already has an active build") {
			t.Fatalf("%s did not reject before tool use: %v: %s", name, err, output)
		}
		report[name] = 1
	}
	reject("external", filepath.Join(root, "build-java-probe.sh"), "external", manifest, base, out)
	reject("app", filepath.Join(root, "build-app-probe.sh"), alias)
	reject("font", filepath.Join(root, "build-font-probe.sh"), out)
	reject("surface", filepath.Join(root, "build-surface-probe.sh"), alias)
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 2 {
		t.Fatalf("rejected writer changed output: %v, %v", entries, err)
	}
	data, err := os.ReadFile(apk)
	if err != nil || string(data) != "prior" {
		t.Fatalf("prior APK changed: %v", err)
	}
	report["prior"] = 1
	// A different directory may build concurrently.
	other := filepath.Join(base, "other")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	acquire := func(path string) {
		t.Helper()
		cmd := exec.Command("bash", "-c", `set -e; source "$1"; voa_lock_output "$2"`, "--", lock, path)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("lock not acquired: %v: %s", err, output)
		}
	}
	acquire(other)
	report["distinct"] = 1
	// Even unexpected process exit releases its file description, without
	// unlinking the lock inode. There are no child tools in this fixture.
	if err := owner.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := owner.Wait(); err == nil {
		t.Fatal("expected killed owner")
	}
	_ = stdin.Close()
	acquire(out)
	after, err := os.Stat(filepath.Join(out, ".voa-build.lock"))
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("lock inode replaced: %v", err)
	}
	report["exit"] = 1
	if dir := os.Getenv("VOA_ANDROID_LOCK_REPORT"); dir != "" {
		data, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "output-lock.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
