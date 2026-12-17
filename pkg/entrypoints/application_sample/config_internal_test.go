package application_sample //nolint:testpackage // tests unexported functions

import (
	"os"
	"path/filepath"

	"github.com/chigopher/pathlib"
	"github.com/spf13/afero"
	"github.com/wrouesnel/golang-template/version"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	. "gopkg.in/check.v1"
)

// ConfigSuite tests the package's internals, from inside it: a file named
// _internal_test.go, in the package itself rather than in _test. go-check's
// hook (suite_test.go) runs these suites too.
type ConfigSuite struct{}

var _ = Suite(&ConfigSuite{})

// TestShippedConfigLoads loads the configuration file shipped beside the
// binary (and in the container image), so it can't drift from
// EntrypointConfig unnoticed.
func (s *ConfigSuite) TestShippedConfigLoads(c *C) {
	shipped := filepath.Join("..", "..", "..", version.Name+".yml")
	config := EntrypointConfig{}
	c.Check(UnmarshalConfig(pathlib.NewPath(shipped), &config), IsNil)
}

// TestConfigFromMemory loads a configuration from an in-memory filesystem:
// pathlib paths take any afero filesystem, so tests need no files on disk.
func (s *ConfigSuite) TestConfigFromMemory(c *C) {
	fs := afero.NewMemMapFs()
	c.Assert(afero.WriteFile(fs, "/config.yml", []byte("{}\n"), 0o600), IsNil)
	config := EntrypointConfig{}
	c.Check(UnmarshalConfig(pathlib.NewPath("/config.yml", pathlib.PathWithAfero(fs)), &config), IsNil)

	c.Check(UnmarshalConfig(pathlib.NewPath("/missing.yml", pathlib.PathWithAfero(fs)), &config), NotNil)
}

func (s *ConfigSuite) TestNextFreePath(c *C) {
	base := filepath.Join(c.MkDir(), "dump")

	first, err := nextFreePath(base)
	c.Assert(err, IsNil)
	c.Check(first, Equals, base+".0")

	c.Assert(os.WriteFile(first, nil, 0o600), IsNil)
	second, err := nextFreePath(base)
	c.Assert(err, IsNil)
	c.Check(second, Equals, base+".1")
}

// TestNextFreePathUncheckable checks a path which can't be checked, here one
// whose directory is a file, is an error rather than a name to try.
func (s *ConfigSuite) TestNextFreePathUncheckable(c *C) {
	file := filepath.Join(c.MkDir(), "file")
	c.Assert(os.WriteFile(file, nil, 0o600), IsNil)
	_, err := nextFreePath(filepath.Join(file, "dump"))
	c.Check(err, NotNil)
}

// TestWriteProfile writes a profile, and logs rather than fails when it is
// disabled or can't be written: a profile is never worth stopping for.
func (s *ConfigSuite) TestWriteProfile(c *C) {
	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)
	dir := c.MkDir()

	writeProfile(logger, "goroutine", filepath.Join(dir, "goroutines.txt"), 1)
	data, err := os.ReadFile(filepath.Join(dir, "goroutines.txt.0"))
	c.Assert(err, IsNil)
	c.Check(string(data), Matches, "(?s)goroutine profile:.*")

	writeProfile(logger, "goroutine", "", 1)
	file := filepath.Join(dir, "file")
	c.Assert(os.WriteFile(file, nil, 0o600), IsNil)
	writeProfile(logger, "goroutine", filepath.Join(file, "dump"), 1)
	c.Assert(os.Mkdir(filepath.Join(dir, "taken.0"), 0o700), IsNil)
	writeProfile(logger, "goroutine", filepath.Join(dir, "taken"), 1)
	if os.Geteuid() == 0 {
		c.Skip("root writes to read-only directories")
	}
	c.Assert(os.Chmod(dir, 0o500), IsNil)
	defer func() { c.Check(os.Chmod(dir, 0o700), IsNil) }()
	writeProfile(logger, "goroutine", filepath.Join(dir, "readonly"), 1)

	var messages []string
	for _, entry := range logs.All() {
		messages = append(messages, entry.Message)
	}
	c.Check(messages, DeepEquals, []string{
		"Wrote profile",
		"Profile requested but writing output disabled",
		"Could not find a path to write the profile to",
		"Wrote profile",
		"Could not write the profile",
	})
}
