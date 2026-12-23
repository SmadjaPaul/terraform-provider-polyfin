package toolchain

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The dependency floors of the provider, kept by the twin repository
// terraform-provider-aiostreams (PLT-882, applied here by PLT-1070).
//
// net/http CVEs fixed in golang.org/x/net are only reached by the packages the
// provider builds with when the module graph resolves a version at or above
// the floor, so the floor is checked here instead of being left to the next
// `go get -u`: a downgrade of go.mod breaks the build.
const (
	goVersionFloor   = "1.26.12"
	xNetVersionFloor = "v0.65.0"
)

// goDirective returns the version written in the `go` directive of go.mod.
func goDirective(t *testing.T) string {
	t.Helper()
	module, err := os.ReadFile(filepath.Join(repositoryRoot(t), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	version := regexp.MustCompile(`(?m)^go\s+(\S+)`).FindStringSubmatch(string(module))
	if version == nil {
		t.Fatal("go.mod has no go directive")
	}
	return version[1]
}

// moduleVersion returns the version go.mod requires for the given module
// path, whether the requirement sits in a require block or on a single
// require line.
func moduleVersion(t *testing.T, module string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`(?m)^(?:require\s+)?[ \t]*` + regexp.QuoteMeta(module) + `[ \t]+(\S+)`)
	version := pattern.FindStringSubmatch(string(content))
	if version == nil {
		return ""
	}
	return version[1]
}

// miseGoVersion returns the Go version pinned in the [tools] table of
// mise.toml.
func miseGoVersion(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), "mise.toml"))
	if err != nil {
		t.Fatal(err)
	}
	version := regexp.MustCompile(`(?m)^go\s*=\s*"([^"]+)"`).FindStringSubmatch(string(content))
	if version == nil {
		t.Fatal("mise.toml pins no go version")
	}
	return version[1]
}

// parseVersion splits a dotted version ("1.26.12", "v0.65.0") into its
// numeric components, ignoring a leading v.
func parseVersion(t *testing.T, version string) []int {
	t.Helper()
	parts := strings.Split(strings.TrimPrefix(version, "v"), ".")
	numbers := make([]int, 0, len(parts))
	for _, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil {
			t.Fatalf("cannot parse version %q: %v", version, err)
		}
		numbers = append(numbers, number)
	}
	return numbers
}

// compareVersions compares two dotted versions and returns -1 when a is
// older than b, 0 when they are equal and 1 when a is newer than b.
func compareVersions(t *testing.T, a, b string) int {
	t.Helper()
	left, right := parseVersion(t, a), parseVersion(t, b)
	for len(left) < len(right) {
		left = append(left, 0)
	}
	for len(right) < len(left) {
		right = append(right, 0)
	}
	for i := range left {
		switch {
		case left[i] < right[i]:
			return -1
		case left[i] > right[i]:
			return 1
		}
	}
	return 0
}

// The Go toolchain of go.mod must stay at or above the floor: an older
// toolchain misses the standard library fixes that go with it, and the
// workflows read the version from go.mod.
func TestGoToolchainMeetsTheFloor(t *testing.T) {
	version := goDirective(t)
	if compareVersions(t, version, goVersionFloor) < 0 {
		t.Errorf("go.mod requires go %s, the floor is go %s: raise the go directive", version, goVersionFloor)
	}
}

// golang.org/x/net carries the net/http code the provider builds with: a
// downgrade below the floor reopens the CVEs PLT-882 and PLT-1070 close.
func TestGolangOrgXNetMeetsTheFloor(t *testing.T) {
	version := moduleVersion(t, "golang.org/x/net")
	if version == "" {
		t.Fatal("go.mod requires no golang.org/x/net")
	}
	if compareVersions(t, version, xNetVersionFloor) < 0 {
		t.Errorf("go.mod requires golang.org/x/net %s, the floor is %s: raise the requirement", version, xNetVersionFloor)
	}
}

// The Go version is pinned in three places of the repository contract: go.mod
// is the authority, mise.toml exposes it to `mise install --locked` and
// mise.lock pins the archives. A drift between go.mod and mise.toml would make
// the tasks and the workflows build with another toolchain than the tests.
func TestMisePinsTheGoVersionOfGoMod(t *testing.T) {
	required, pinned := goDirective(t), miseGoVersion(t)
	if required != pinned {
		t.Errorf("mise.toml pins go %s but go.mod requires go %s", pinned, required)
	}
}
