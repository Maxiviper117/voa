// Command voa-android packages the current Go main package as a debug APK.
package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const module = "github.com/Maxiviper117/voa"
const activity = "io.voa.appprobe.AppActivity"

var applicationID = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

func manifest(id, label string) ([]byte, error) {
	if len(id) > 255 || !applicationID.MatchString(id) || id == "io.voa.appprobe" || id == "io.voa.fontprobe" {
		return nil, errors.New("application ID must be a distinct lowercase reverse-domain name, e.g. com.example.counter")
	}
	if !utf8.ValidString(label) || strings.TrimSpace(label) != label || label == "" || utf8.RuneCountInString(label) > 80 ||
		strings.IndexFunc(label, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return nil, errors.New("label must be 1–80 printable characters without leading or trailing whitespace")
	}
	// A leading resource reference is not a literal launcher label. Reject
	// it rather than allowing the manifest to refer to an absent resource.
	if strings.HasPrefix(label, "@") || strings.HasPrefix(label, "?") {
		return nil, errors.New("label must be literal text, not a resource reference")
	}
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(label)); err != nil {
		return nil, err
	}
	return []byte(fmt.Sprintf(`<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="%s" android:versionCode="1" android:versionName="0.1.0">
    <uses-sdk android:minSdkVersion="31" android:targetSdkVersion="35"/>
    <application android:label="%s" android:hasCode="true" android:debuggable="true" android:extractNativeLibs="false" android:theme="@android:style/Theme.Material.Light.NoActionBar">
        <activity android:name="%s" android:exported="true" android:windowSoftInputMode="adjustResize">
            <intent-filter><action android:name="android.intent.action.MAIN"/><category android:name="android.intent.category.LAUNCHER"/></intent-filter>
        </activity>
    </application>
</manifest>
`, id, escaped.String(), activity)), nil
}

func run(args []string) error {
	fs := flag.NewFlagSet("voa-android", flag.ContinueOnError)
	id := fs.String("id", "", "distinct reverse-domain Android application ID")
	label := fs.String("label", "", "launcher label")
	out := fs.String("out", "", "output directory for APK and its debug signing key")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || *out == "" {
		return errors.New("usage: voa-android -id com.example.counter -label Counter -out ./dist/android")
	}
	contents, err := manifest(*id, *label)
	if err != nil {
		return err
	}
	appdir, err := os.Getwd()
	if err != nil {
		return err
	}
	output, err := filepath.Abs(*out)
	if err != nil {
		return err
	}
	// Resolve assets in the exact dependency selected by this application's
	// module (including a local replace), never an unrelated installed copy.
	cmd := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", module)
	cmd.Stderr = os.Stderr
	result, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("resolve Voa dependency: %w", err)
	}
	root := strings.TrimSpace(string(result))
	if !filepath.IsAbs(root) {
		return errors.New("Voa module has no resolved source directory")
	}
	script := filepath.Join(root, "tools", "android", "build-java-probe.sh")
	// Verify the app actually depends on the Android adapter (Android-only
	// mains are supported). A missing registration still fails closed at launch.
	list := exec.Command("go", "list", "-buildvcs=false", "-deps", "-f", "{{.ImportPath}} {{.Name}}", ".")
	list.Env = append(os.Environ(), "GOOS=android", "GOARCH=arm64", "CGO_ENABLED=1")
	list.Stderr = os.Stderr
	deps, err := list.Output()
	if err != nil {
		return fmt.Errorf("resolve Android app dependencies: %w", err)
	}
	if !strings.HasSuffix(strings.TrimSpace(string(deps)), " main") {
		return errors.New("current package is not a Go main package")
	}
	if !strings.Contains("\n"+string(deps), "\n"+module+"/android android\n") {
		return errors.New("the current Go main package must import voa/android and register a Program in init")
	}
	dir, err := os.MkdirTemp("", "voa-android-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "AndroidManifest.xml")
	if err := os.WriteFile(path, contents, 0600); err != nil {
		return err
	}
	build := exec.Command("bash", script, "external", path, appdir, output)
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	return build.Run()
}

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
