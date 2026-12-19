//go:build mage

// =============================================================================
// magefile.go — BlanketOps Environments Server local pipeline
//
// Mirrors ci.yml and release.yml so a green `mage` locally means a green CI.
//
//   mage            — same as `mage ci`
//   mage ci         — verify, vet, lint, test, build (what ci.yml runs)
//   mage prerelease — ci + cross-build + checksums + release-notes preview
//                     (what release.yml builds, minus signing and publishing)
//
// Tools are pinned and installed into ./bin. golangci-lint is rebuilt
// automatically when its version or the Go toolchain it was built with
// drifts from go.mod — a stale binary can't read newer export data.
//
// Every command streams its output (sh.RunV), so findings are never hidden
// behind a bare exit code.
// =============================================================================

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

const (
	binaryName          = "environments-server"
	golangciLintVersion = "v2.15.0" // keep in step with ci.yml
	binDir              = "bin"
	distDir             = "dist"
	coverFile           = "coverage.out"
	ldflags             = "-s -w"
)

// release.yml's build matrix.
var releaseTargets = []string{
	"linux/amd64",
	"linux/arm64",
	"darwin/amd64",
	"darwin/arm64",
}

// Default target when running `mage` with no arguments.
var Default = CI

// ─────────────────────────────────────────────────────────────────────────────
// Pipelines
// ─────────────────────────────────────────────────────────────────────────────

// CI runs the same checks as ci.yml: verify, vet, lint, test, build.
func CI() {
	mg.SerialDeps(Verify, Vet, Lint, Test, Build)
	fmt.Println("\n✅ CI checks passed")
}

// PreRelease runs CI, then the release.yml build: cross-compiled binaries,
// checksums.txt and a release-notes preview. Nothing is signed or published.
func PreRelease() {
	mg.SerialDeps(CI, BuildAll, ReleaseNotes)
	fmt.Printf("\n✅ Pre-release ready — artifacts in ./%s\n", distDir)
}

// ─────────────────────────────────────────────────────────────────────────────
// Checks
// ─────────────────────────────────────────────────────────────────────────────

// Verify downloads and verifies modules, and fails if go.mod/go.sum are untidy.
func Verify() error {
	if err := sh.RunV("go", "mod", "download"); err != nil {
		return err
	}
	if err := sh.RunV("go", "mod", "verify"); err != nil {
		return err
	}
	if err := sh.RunV("go", "mod", "tidy", "-diff"); err != nil {
		return errors.New("go.mod/go.sum are not tidy — run `go mod tidy`")
	}
	return nil
}

// Vet runs go vet.
func Vet() error {
	return sh.RunV("go", "vet", "./...")
}

// Lint runs the pinned golangci-lint against .golangci.yml.
func Lint() error {
	mg.Deps(Tools)
	return sh.RunV(golangciLint(), "run", "./...")
}

// Fmt applies the formatters configured in .golangci.yml.
func Fmt() error {
	mg.Deps(Tools)
	return sh.RunV(golangciLint(), "fmt")
}

// Test runs the race-enabled test suite, uncached.
func Test() error {
	return sh.RunV("go", "test", "-race", "-count=1", "./...")
}

// Cover runs tests with coverage and prints the per-function summary.
func Cover() error {
	if err := sh.RunV("go", "test", "-count=1", "-coverprofile="+coverFile, "./..."); err != nil {
		return err
	}
	return sh.RunV("go", "tool", "cover", "-func="+coverFile)
}

// ─────────────────────────────────────────────────────────────────────────────
// Build
// ─────────────────────────────────────────────────────────────────────────────

// Build compiles the server for this machine into ./bin.
func Build() error {
	out := filepath.Join(binDir, binaryName)
	if err := goBuild("", "", out); err != nil {
		return err
	}
	fmt.Printf("Built %s\n", out)
	return nil
}

// BuildAll cross-compiles release.yml's targets into ./dist with checksums.txt.
func BuildAll() error {
	if err := os.RemoveAll(distDir); err != nil {
		return err
	}
	if err := os.MkdirAll(distDir, 0o750); err != nil {
		return err
	}
	for _, t := range releaseTargets {
		goos, goarch, _ := strings.Cut(t, "/")
		out := filepath.Join(distDir, fmt.Sprintf("%s-%s-%s", binaryName, goos, goarch))
		fmt.Printf("Building %s\n", out)
		if err := goBuild(goos, goarch, out); err != nil {
			return err
		}
	}
	return writeChecksums()
}

// Run builds and starts the server locally.
func Run() error {
	mg.Deps(Build)
	return sh.RunV(filepath.Join(binDir, binaryName))
}

// ─────────────────────────────────────────────────────────────────────────────
// Release helpers
// ─────────────────────────────────────────────────────────────────────────────

// ReleaseNotes previews the unreleased git-cliff notes into dist/RELEASE_NOTES.md.
func ReleaseNotes() error {
	if _, err := exec.LookPath("git-cliff"); err != nil {
		fmt.Println("⚠️  git-cliff not installed — skipping release-notes preview")
		return nil
	}
	if err := os.MkdirAll(distDir, 0o750); err != nil {
		return err
	}
	out := filepath.Join(distDir, "RELEASE_NOTES.md")
	if err := sh.RunV("git-cliff", "--config", ".cliff.toml", "--unreleased", "--output", out); err != nil {
		return err
	}
	fmt.Printf("Release notes preview: %s\n", out)
	return nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Housekeeping
// ─────────────────────────────────────────────────────────────────────────────

// Tools installs pinned tools into ./bin, rebuilding on version or Go drift.
func Tools() error {
	goVersion, err := sh.Output("go", "env", "GOVERSION")
	if err != nil {
		return err
	}
	want := strings.TrimPrefix(golangciLintVersion, "v")
	if out, err := sh.Output(golangciLint(), "version"); err == nil &&
		strings.Contains(out, "version "+want) &&
		strings.Contains(out, "built with "+goVersion) {
		return nil
	}

	fmt.Printf("Installing golangci-lint %s (built with %s) into ./%s\n", golangciLintVersion, goVersion, binDir)
	absBin, err := filepath.Abs(binDir)
	if err != nil {
		return err
	}
	return sh.RunWithV(
		map[string]string{"GOBIN": absBin},
		"go", "install", "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@"+golangciLintVersion,
	)
}

// Clean removes build output and coverage files. Pinned tools in ./bin stay.
func Clean() error {
	for _, p := range []string{distDir, coverFile, filepath.Join(binDir, binaryName)} {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────────
// internals
// ─────────────────────────────────────────────────────────────────────────────

func golangciLint() string {
	return filepath.Join(binDir, "golangci-lint")
}

func goBuild(goos, goarch, out string) error {
	env := map[string]string{"CGO_ENABLED": "0"}
	if goos != "" {
		env["GOOS"] = goos
	}
	if goarch != "" {
		env["GOARCH"] = goarch
	}
	return sh.RunWithV(env, "go", "build", "-trimpath", "-ldflags="+ldflags, "-o", out, ".")
}

func writeChecksums() error {
	entries, err := os.ReadDir(distDir)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), binaryName+"-") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	var b strings.Builder
	for _, name := range names {
		sum, err := sha256File(filepath.Join(distDir, name))
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s  %s\n", sum, name)
	}
	path := filepath.Join(distDir, "checksums.txt")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		return err
	}
	fmt.Print(b.String())
	return nil
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
