package magebuild //nolint:testpackage // tests unexported functions

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/semver"

	. "gopkg.in/check.v1"
)

// TestMagebuild hooks go-check into go test, once for the package. It isn't
// named Test, as usual, since that is the package's test target.
func TestMagebuild(t *testing.T) { TestingT(t) }

// chdir changes to dir until the test ends, as git and the build read the
// working directory.
func chdir(c *C, dir string) func() {
	old, err := os.Getwd()
	c.Assert(err, IsNil)
	c.Assert(os.Chdir(dir), IsNil)
	return func() { c.Check(os.Chdir(old), IsNil) }
}

// VersionSuite tests describe, the version stamped into binaries and release
// names, in a repository of the test's own.
type VersionSuite struct {
	restore func()
	env     map[string]string
}

var _ = Suite(&VersionSuite{})

// versionEnv is the environment the version is worked out from, which the
// tests set for themselves.
var versionEnv = []string{"VERSION_TAG_MATCH", "VERSION", "GIT_DIR"}

func (s *VersionSuite) SetUpTest(c *C) {
	// The project's own VERSION_TAG_MATCH, if any, isn't the test's.
	s.env = map[string]string{}
	for _, name := range versionEnv {
		if v, ok := os.LookupEnv(name); ok {
			s.env[name] = v
			c.Assert(os.Unsetenv(name), IsNil)
		}
	}
	s.restore = chdir(c, c.MkDir())
	s.git(c, "init", "-q", "-b", "main")
	s.commit(c, "first")
}

func (s *VersionSuite) TearDownTest(c *C) {
	s.restore()
	for _, name := range versionEnv {
		c.Check(os.Unsetenv(name), IsNil)
	}
	for name, v := range s.env {
		c.Check(os.Setenv(name, v), IsNil)
	}
}

// git runs git in the test's repository, without the user's configuration.
func (s *VersionSuite) git(c *C, args ...string) string {
	cmd := exec.Command("git", append([]string{
		"-c", "user.name=test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false",
	}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	c.Assert(err, IsNil, Commentf("git %v: %s", args, out))
	return strings.TrimSpace(string(out))
}

// commit commits a change to a tracked file.
func (s *VersionSuite) commit(c *C, content string) {
	c.Assert(os.WriteFile("file.txt", []byte(content), 0o600), IsNil)
	s.git(c, "add", "file.txt")
	s.git(c, "commit", "-q", "-m", content)
}

func (s *VersionSuite) hash(c *C) string {
	return s.git(c, "rev-parse", "--short=7", "HEAD")
}

func (s *VersionSuite) describe(c *C) string {
	v, err := describe()
	c.Assert(err, IsNil)
	c.Check(semver.IsValid(v), Equals, true, Commentf("%s is not a semantic version", v))
	return v
}

func (s *VersionSuite) TestBeforeAnyTag(c *C) {
	s.commit(c, "second")
	c.Check(s.describe(c), Equals, "v0.0.1-dev.2.g"+s.hash(c))
}

func (s *VersionSuite) TestTaggedCommit(c *C) {
	s.git(c, "tag", "v1.2.3")
	c.Check(s.describe(c), Equals, "v1.2.3")
}

func (s *VersionSuite) TestAfterTag(c *C) {
	s.git(c, "tag", "v1.2.3")
	s.commit(c, "second")
	s.commit(c, "third")
	c.Check(s.describe(c), Equals, "v1.2.4-dev.2.g"+s.hash(c))
}

func (s *VersionSuite) TestDirty(c *C) {
	s.git(c, "tag", "v1.2.3")
	c.Assert(os.WriteFile("file.txt", []byte("changed"), 0o600), IsNil)
	c.Check(s.describe(c), Equals, "v1.2.4-dev.0.g"+s.hash(c)+"-dirty")
}

func (s *VersionSuite) TestUntrackedFilesAreNotDirty(c *C) {
	s.git(c, "tag", "v1.2.3")
	c.Assert(os.WriteFile("untracked.txt", nil, 0o600), IsNil)
	c.Check(s.describe(c), Equals, "v1.2.3")
}

func (s *VersionSuite) TestBranch(c *C) {
	s.git(c, "tag", "v1.2.3")
	s.git(c, "checkout", "-q", "-b", "feature/New_thing")
	s.commit(c, "second")
	c.Check(s.describe(c), Equals, "v1.2.4-branch-feature-New-thing.1.g"+s.hash(c))
}

func (s *VersionSuite) TestTagMatch(c *C) {
	s.git(c, "tag", "v9.0.0")
	s.commit(c, "second")
	s.git(c, "tag", "app-v1.2.3")
	c.Assert(os.Setenv("VERSION_TAG_MATCH", "app-v*"), IsNil)
	c.Check(s.describe(c), Equals, "v1.2.3")
}

func (s *VersionSuite) TestPreReleaseTag(c *C) {
	s.git(c, "tag", "v1.3.0-rc1")
	c.Check(s.describe(c), Equals, "v1.3.0-rc1")
}

func (s *VersionSuite) TestAfterPreReleaseTag(c *C) {
	s.git(c, "tag", "v1.3.0-rc.1")
	s.commit(c, "second")
	c.Check(s.describe(c), Equals, "v1.3.0-rc.1.dev.1.g"+s.hash(c))
}

// TestTagNotAVersionFails checks a tag which isn't vX.Y.Z stops the build,
// rather than stamping it v0.0.0, and VERSION_TAG_MATCH passes over it.
func (s *VersionSuite) TestTagNotAVersionFails(c *C) {
	s.git(c, "tag", "v1.2.3")
	s.commit(c, "second")
	s.git(c, "tag", "v1.4")
	_, err := describe()
	c.Check(err, ErrorMatches, `.*"v1\.4-0-g[0-9a-f]+", not a vX\.Y\.Z.*VERSION_TAG_MATCH.*`)
	c.Check(func() { getVersion() }, PanicMatches, `working out the version.*v1\.4.*`)

	c.Assert(os.Setenv("VERSION_TAG_MATCH", "v[0-9]*.[0-9]*.[0-9]*"), IsNil)
	c.Check(s.describe(c), Equals, "v1.2.4-dev.1.g"+s.hash(c))
}

func (s *VersionSuite) TestVersionFromEnvironment(c *C) {
	s.git(c, "tag", "v1.4")
	c.Assert(os.Setenv("VERSION", "v2.0.0"), IsNil)
	c.Check(getVersion(), Equals, "v2.0.0")
}

func (s *VersionSuite) TestNoRepositoryIsVersionZero(c *C) {
	c.Assert(os.Setenv("GIT_DIR", c.MkDir()+"/none"), IsNil)
	c.Check(getVersion(), Equals, "v0.0.0")
}

// TestVersionsSortInBuildOrder checks the promise describe makes: versions
// sort in the order builds were made, a release above its pre-releases, and
// the default branch's builds above other branches'.
func (s *VersionSuite) TestVersionsSortInBuildOrder(c *C) {
	s.git(c, "tag", "v1.2.3")
	tagged := s.describe(c)
	s.commit(c, "second")
	dev1 := s.describe(c)
	s.commit(c, "third")
	dev2 := s.describe(c)
	s.git(c, "checkout", "-q", "-b", "feature")
	s.commit(c, "fourth")
	branch := s.describe(c)
	s.git(c, "checkout", "-q", "main")
	s.git(c, "tag", "v1.2.4")
	released := s.describe(c)

	checkOrdered(c, tagged, branch, dev1, dev2, released)
}

// TestPreReleasesSortInBuildOrder checks builds after a pre-release sort
// above it, and below the next pre-release and the release.
func (s *VersionSuite) TestPreReleasesSortInBuildOrder(c *C) {
	s.git(c, "tag", "v1.2.3")
	s.commit(c, "second")
	s.git(c, "tag", "v1.3.0-rc1")
	rc1 := s.describe(c)
	s.commit(c, "third")
	dev := s.describe(c)
	s.git(c, "tag", "v1.3.0-rc2")
	rc2 := s.describe(c)
	s.commit(c, "fourth")
	s.git(c, "tag", "v1.3.0")
	released := s.describe(c)

	checkOrdered(c, "v1.2.3", rc1, dev, rc2, released)
}

func checkOrdered(c *C, ordered ...string) {
	for i := 1; i < len(ordered); i++ {
		c.Check(semver.Compare(ordered[i-1], ordered[i]), Equals, -1,
			Commentf("%s should sort below %s", ordered[i-1], ordered[i]))
	}
}

func (s *VersionSuite) TestVersionShort(c *C) {
	saved := version
	defer func() { version = saved }()
	for v, short := range map[string]string{
		"v1.2.4-dev.2.gabc1234-dirty": "v1.2.4",
		"v1.2.3":                      "v1.2.3",
		"v1.2.3+build":                "v1.2.3",
		"v1.3.0-rc1.dev.1.gabc1234":   "v1.3.0",
		"not a version":               "v0.0.0",
	} {
		version = v
		c.Check(getVersionShort(), Equals, short, Commentf("version %s", v))
	}
}

// StampSuite tests the stamp beside the binaries, which builds them again
// when the link flags change though no source did.
type StampSuite struct {
	restore func()
	version string
}

var _ = Suite(&StampSuite{})

func (s *StampSuite) SetUpTest(c *C) {
	dir := c.MkDir()
	c.Assert(os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n"), 0o600), IsNil)
	s.restore = chdir(c, dir)
	s.version = version
}

func (s *StampSuite) TearDownTest(c *C) {
	s.restore()
	version = s.version
}

func (s *StampSuite) TestLDFlagsNameTheVersion(c *C) {
	version = "v1.2.3"
	c.Check(ldflags(), Matches, ".*-X example.com/app/version.Version=v1.2.3( .*|$)")
}

func (s *StampSuite) TestStampChangesOnlyWithTheFlags(c *C) {
	dir := c.MkDir()
	version = "v1.2.3"
	stamp, err := ldflagsStamp(dir)
	c.Assert(err, IsNil)
	before, err := os.Stat(stamp)
	c.Assert(err, IsNil)

	// The same flags leave the stamp alone, so nothing builds again.
	_, err = ldflagsStamp(dir)
	c.Assert(err, IsNil)
	after, err := os.Stat(stamp)
	c.Assert(err, IsNil)
	c.Check(after.ModTime(), Equals, before.ModTime())

	// A new version (a commit) rewrites it.
	version = "v1.2.4-dev.1.gabc1234"
	_, err = ldflagsStamp(dir)
	c.Assert(err, IsNil)
	data, err := os.ReadFile(stamp)
	c.Assert(err, IsNil)
	c.Check(string(data), Matches, ".*v1.2.4-dev.1.gabc1234.*")
}

// NodeSuite tests installing Node.js from its release archives, offline.
type NodeSuite struct{}

var _ = Suite(&NodeSuite{})

func (s *NodeSuite) TestVersionMatches(c *C) {
	c.Check(nodeVersionMatches("v22.23.3", "22"), Equals, true)
	c.Check(nodeVersionMatches("22.23.3\n", "22.23"), Equals, true)
	c.Check(nodeVersionMatches("v22.23.3", "22.23.3"), Equals, true)
	c.Check(nodeVersionMatches("v220.1.0", "22"), Equals, false)
	c.Check(nodeVersionMatches("v22.2.0", "22.23"), Equals, false)
}

func (s *NodeSuite) TestWantedVersion(c *C) {
	saved := curDir
	defer func() { curDir = saved }()
	curDir = c.MkDir()
	nvmrc := filepath.Join(curDir, ".nvmrc")

	c.Assert(os.WriteFile(nvmrc, []byte("v22.23\n"), 0o600), IsNil)
	want, err := nodeWantedVersion()
	c.Check(err, IsNil)
	c.Check(want, Equals, "22.23")

	c.Assert(os.WriteFile(nvmrc, []byte("lts/*\n"), 0o600), IsNil)
	_, err = nodeWantedVersion()
	c.Check(err, ErrorMatches, ".*unsupported Node.js version.*")
}

func (s *NodeSuite) TestArchiveChecksum(c *C) {
	sums := []byte("aaa  node-v22.1.0-linux-x64.tar.xz\nbbb  node-v22.1.0-linux-x64.tar.gz\n")
	sum, err := nodeArchiveChecksum(sums, "node-v22.1.0-linux-x64.tar.gz")
	c.Check(err, IsNil)
	c.Check(sum, Equals, "bbb")

	_, err = nodeArchiveChecksum(sums, "node-v22.1.0-darwin-arm64.tar.gz")
	c.Check(err, NotNil)
}

// tarGz builds a gzipped tarball of entries.
func tarGz(c *C, entries ...*tar.Header) []byte {
	buf := new(bytes.Buffer)
	gz := gzip.NewWriter(buf)
	tw := tar.NewWriter(gz)
	for _, hdr := range entries {
		if hdr.Typeflag == tar.TypeReg {
			hdr.Size = int64(len(hdr.Name))
		}
		c.Assert(tw.WriteHeader(hdr), IsNil)
		if hdr.Typeflag == tar.TypeReg {
			_, err := tw.Write([]byte(hdr.Name))
			c.Assert(err, IsNil)
		}
	}
	c.Assert(tw.Close(), IsNil)
	c.Assert(gz.Close(), IsNil)
	return buf.Bytes()
}

func (s *NodeSuite) TestExtractStripsTheTopDirectory(c *C) {
	dir := c.MkDir()
	archive := tarGz(c,
		&tar.Header{Name: "node-v22/", Typeflag: tar.TypeDir, Mode: 0o755},
		&tar.Header{Name: "node-v22/bin/node", Typeflag: tar.TypeReg, Mode: 0o755},
		&tar.Header{Name: "node-v22/bin/npm", Typeflag: tar.TypeSymlink, Linkname: "../lib/npm-cli.js"},
	)
	c.Assert(extractTarGz(archive, dir, 1), IsNil)

	info, err := os.Stat(filepath.Join(dir, "bin", "node"))
	c.Assert(err, IsNil)
	c.Check(info.Mode().Perm(), Equals, os.FileMode(0o755))
	link, err := os.Readlink(filepath.Join(dir, "bin", "npm"))
	c.Check(err, IsNil)
	c.Check(link, Equals, "../lib/npm-cli.js")
}

func (s *NodeSuite) TestExtractRefusesPathsOutsideTheDirectory(c *C) {
	parent := c.MkDir()
	dir := filepath.Join(parent, "node")
	archive := tarGz(c, &tar.Header{Name: "node-v22/../../escaped", Typeflag: tar.TypeReg, Mode: 0o644})
	c.Check(extractTarGz(archive, dir, 1), ErrorMatches, "unsafe path.*")
	_, err := os.Stat(filepath.Join(parent, "escaped"))
	c.Check(os.IsNotExist(err), Equals, true)

	archive = tarGz(c, &tar.Header{Name: "node-v22/bin/x", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	c.Check(extractTarGz(archive, dir, 1), ErrorMatches, "unsafe symlink.*")
}

// SourceSuite tests what the build treats as the project's source.
type SourceSuite struct {
	config Config
}

var _ = Suite(&SourceSuite{})

func (s *SourceSuite) SetUpTest(c *C)    { s.config = config }
func (s *SourceSuite) TearDownTest(c *C) { config = s.config }

func (s *SourceSuite) TestSkipDirs(c *C) {
	config = Config{SkipDirs: []string{"tools/vm", "output-*"}}
	c.Check(skipDir("tools/vm"), Equals, true)
	c.Check(skipDir("tools/vm2"), Equals, false)
	c.Check(skipDir("output-x86"), Equals, true)
	// A prefix with * matches top-level directories only.
	c.Check(skipDir("pkg/output-x86"), Equals, false)
}

func (s *SourceSuite) TestCmdOSes(c *C) {
	config = Config{CmdOSes: map[string][]string{"linux-tool": {"linux"}}}
	linux := Platform{"linux", "amd64", ""}
	windows := Platform{"windows", "amd64", ".exe"}
	c.Check(buildsOn("linux-tool", linux), Equals, true)
	c.Check(buildsOn("linux-tool", windows), Equals, false)
	c.Check(buildsOn("anything-else", windows), Equals, true)
}

// TestListCmds checks commands are cmd/'s directories, and a library, with
// no cmd/, has none rather than failing.
func (s *SourceSuite) TestListCmds(c *C) {
	dir := c.MkDir()
	c.Assert(os.Mkdir(filepath.Join(dir, "tool"), 0o700), IsNil)
	c.Assert(os.WriteFile(filepath.Join(dir, "README.md"), nil, 0o600), IsNil)
	cmds, err := listCmds(dir)
	c.Assert(err, IsNil)
	c.Check(cmds, DeepEquals, []string{"tool"})

	cmds, err = listCmds(filepath.Join(dir, "missing"))
	c.Assert(err, IsNil)
	c.Check(cmds, HasLen, 0)

	_, err = listCmds(filepath.Join(dir, "README.md"))
	c.Check(err, NotNil)
}

func (s *SourceSuite) TestPackageFiles(c *C) {
	files := []string{
		"/src/pkg/a/a.go",
		"/src/pkg/a/embedded.yml", // beside Go files: a package may embed it
		"/src/docs/diagram.png",   // no Go files beside it
		"/src/templates/x.tmpl",
	}
	c.Check(packageFiles(files), DeepEquals, []string{
		"/src/pkg/a/a.go",
		"/src/pkg/a/embedded.yml",
		"/src/templates/x.tmpl",
	})
}

// CoverageSuite tests which of .coverage's profiles Coverage merges.
type CoverageSuite struct {
	saved string
}

var _ = Suite(&CoverageSuite{})

func (s *CoverageSuite) SetUpTest(c *C) {
	s.saved = coverageDir
	coverageDir = c.MkDir()
}

func (s *CoverageSuite) TearDownTest(c *C) {
	coverageDir = s.saved
}

// TestStaleProfilesPassedOver checks a removed package's profile, left from
// an earlier Test, isn't merged: go tool cover fails on its files.
func (s *CoverageSuite) TestStaleProfilesPassedOver(c *C) {
	for _, pkg := range []string{"example.com/m/kept", "example.com/m/removed"} {
		c.Assert(os.WriteFile(coverProfile(pkg), []byte("mode: count\n"), 0o600), IsNil)
	}
	found, stale, err := coverProfiles([]string{"example.com/m/kept", "example.com/m/untested"})
	c.Assert(err, IsNil)
	c.Check(found, DeepEquals, []string{coverProfile("example.com/m/kept")})
	c.Check(stale, DeepEquals, []string{coverProfile("example.com/m/removed")})
}

// TestNoProfiles checks no .coverage at all is no profiles, not an error:
// Coverage reports that, rather than merging nothing to 0%.
func (s *CoverageSuite) TestNoProfiles(c *C) {
	coverageDir = filepath.Join(coverageDir, "missing")
	found, stale, err := coverProfiles([]string{"example.com/m/kept"})
	c.Assert(err, IsNil)
	c.Check(found, HasLen, 0)
	c.Check(stale, HasLen, 0)
}
