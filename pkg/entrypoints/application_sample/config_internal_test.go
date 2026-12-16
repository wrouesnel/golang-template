package application_sample //nolint:testpackage // tests unexported functions

import (
	"os"
	"path/filepath"

	"github.com/chigopher/pathlib"
	"github.com/spf13/afero"
	"github.com/wrouesnel/golang-template/version"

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

	first, ok := nextFreePath(base)
	c.Assert(ok, Equals, true)
	c.Check(first, Equals, base+".0")

	c.Assert(os.WriteFile(first, nil, 0o600), IsNil)
	second, ok := nextFreePath(base)
	c.Assert(ok, Equals, true)
	c.Check(second, Equals, base+".1")
}
