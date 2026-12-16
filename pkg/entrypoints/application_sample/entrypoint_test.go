package application_sample_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/wrouesnel/ctxstdio"
	"github.com/wrouesnel/golang-template/pkg/entrypoints/application_sample"
	"github.com/wrouesnel/golang-template/version"

	. "gopkg.in/check.v1"
)

// EntrypointSuite tests the application end to end, as its command line does:
// by calling Entrypoint with arguments, and reading its exit code, its output
// and the files it writes. Entrypoint takes its standard streams from the
// context (ctxstdio), so tests capture them in buffers rather than the
// process's own.
type EntrypointSuite struct {
	// dir is a temporary directory of the test's own: go-check removes it
	// after the test.
	dir string
	// env are the environment variables the test set, with their values
	// before it, which TearDownTest puts back.
	env map[string]*string
}

var _ = Suite(&EntrypointSuite{})

func (s *EntrypointSuite) SetUpTest(c *C) {
	s.dir = c.MkDir()
	s.env = map[string]*string{}
}

func (s *EntrypointSuite) TearDownTest(c *C) {
	for name, value := range s.env {
		if value == nil {
			c.Check(os.Unsetenv(name), IsNil)
		} else {
			c.Check(os.Setenv(name, *value), IsNil)
		}
	}
}

// setenv sets an environment variable for the rest of the test.
func (s *EntrypointSuite) setenv(c *C, name, value string) {
	if _, saved := s.env[name]; !saved {
		if old, ok := os.LookupEnv(name); ok {
			s.env[name] = &old
		} else {
			s.env[name] = nil
		}
	}
	c.Assert(os.Setenv(name, value), IsNil)
}

// run invokes the entrypoint as though from the command line and captures its
// output.
func (s *EntrypointSuite) run(args ...string) (int, string, string) {
	stdOut, stdErr := new(bytes.Buffer), new(bytes.Buffer)
	ctx := ctxstdio.Set(context.Background(), stdOut, stdErr, io.NopCloser(strings.NewReader("")))
	exitCode := application_sample.Entrypoint(ctx, args)
	return exitCode, stdOut.String(), stdErr.String()
}

// writeFile writes a file into the test's directory and returns its path.
func (s *EntrypointSuite) writeFile(c *C, name, content string) string {
	filePath := filepath.Join(s.dir, name)
	c.Assert(os.WriteFile(filePath, []byte(content), 0o600), IsNil)
	return filePath
}

// config writes an empty configuration file and returns the arguments which
// load it, as most tests need one.
func (s *EntrypointSuite) config(c *C) []string {
	return []string{"--config-file", s.writeFile(c, "config.yml", "{}\n")}
}

// logLines decodes the JSON log lines in a file.
func logLines(c *C, logPath string) []map[string]interface{} {
	data, err := os.ReadFile(logPath)
	c.Assert(err, IsNil)
	lines := []map[string]interface{}{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		entry := map[string]interface{}{}
		c.Assert(json.Unmarshal([]byte(line), &entry), IsNil, Commentf("log line %q", line))
		lines = append(lines, entry)
	}
	return lines
}

func (s *EntrypointSuite) TestVersion(c *C) {
	exitCode, stdOut, _ := s.run("--version")
	c.Check(exitCode, Equals, 0)
	c.Check(stdOut, Matches, "(?s).*"+version.Version+".*")
}

func (s *EntrypointSuite) TestHelpNamesEnvironmentVariables(c *C) {
	exitCode, stdOut, _ := s.run("--help")
	c.Check(exitCode, Equals, 0)
	c.Check(stdOut, Matches, "(?s).*\\$"+application_sample.EnvPrefix()+"_LOG_LEVEL.*")
}

func (s *EntrypointSuite) TestRun(c *C) {
	exitCode, _, _ := s.run(s.config(c)...)
	c.Check(exitCode, Equals, 0)
}

func (s *EntrypointSuite) TestInvalidFlagFails(c *C) {
	exitCode, _, stdErr := s.run("--no-such-flag")
	c.Check(exitCode, Not(Equals), 0)
	c.Check(stdErr, Matches, "(?s).*no-such-flag.*")
}

func (s *EntrypointSuite) TestMissingConfigFileFails(c *C) {
	exitCode, _, _ := s.run("--config-file", filepath.Join(s.dir, "missing.yml"))
	c.Check(exitCode, Equals, 1)
}

func (s *EntrypointSuite) TestInvalidConfigFileFails(c *C) {
	exitCode, _, _ := s.run("--config-file", s.writeFile(c, "config.yml", "{ not yaml\n"))
	c.Check(exitCode, Equals, 1)
}

// TestJSONLogs reads what the application logs, written as JSON to a file.
func (s *EntrypointSuite) TestJSONLogs(c *C) {
	logPath := filepath.Join(s.dir, "log.json")
	args := append(s.config(c), "--log-format=json", "--log-output-paths="+logPath)
	exitCode, _, _ := s.run(args...)
	c.Assert(exitCode, Equals, 0)

	messages := []interface{}{}
	for _, entry := range logLines(c, logPath) {
		messages = append(messages, entry["msg"])
	}
	c.Check(messages, DeepEquals, []interface{}{"Application started", "Exiting normally"})
}

// TestInvalidLogLevelIsLogged checks that a bad --log-level, found before the
// logger exists, is still reported once it does.
func (s *EntrypointSuite) TestInvalidLogLevelIsLogged(c *C) {
	logPath := filepath.Join(s.dir, "log.json")
	args := append(s.config(c), "--log-level=loud", "--log-format=json", "--log-output-paths="+logPath)
	exitCode, _, _ := s.run(args...)
	c.Check(exitCode, Equals, 0)

	lines := logLines(c, logPath)
	c.Assert(lines, Not(HasLen), 0)
	c.Check(lines[0]["level"], Equals, "error")
	c.Check(lines[0]["msg"], Matches, ".*loud.*")
}

func (s *EntrypointSuite) TestProfiles(c *C) {
	cpuProfile := filepath.Join(s.dir, "cpu.pprof")
	memProfile := filepath.Join(s.dir, "mem.pprof")
	args := append(s.config(c), "--cpu-profile", "--cpu-profile-output-path="+cpuProfile,
		"--mem-profile", "--mem-profile-output-path="+memProfile)
	exitCode, _, _ := s.run(args...)
	c.Assert(exitCode, Equals, 0)

	// The memory profile is numbered, so repeated dumps don't overwrite it.
	for _, profile := range []string{cpuProfile, memProfile + ".0"} {
		info, err := os.Stat(profile)
		c.Assert(err, IsNil, Commentf("profile %s", profile))
		c.Check(info.Size(), Not(Equals), int64(0), Commentf("profile %s", profile))
	}
}

func (s *EntrypointSuite) TestConfigFileFromEnvironment(c *C) {
	envName := application_sample.EnvPrefix() + "_CONFIG_FILE"
	c.Assert(strings.ContainsAny(envName, "-."), Equals, false,
		Commentf("environment variable %q can't be set from a shell", envName))

	s.setenv(c, envName, filepath.Join(s.dir, "missing.yml"))
	exitCode, _, _ := s.run()
	c.Check(exitCode, Equals, 1, Commentf("%s names a missing file", envName))

	s.setenv(c, envName, s.writeFile(c, "config.yml", "{}\n"))
	exitCode, _, _ = s.run()
	c.Check(exitCode, Equals, 0, Commentf("%s names a configuration file", envName))
}

// TestVersionNotReadFromEnvironment checks that $PREFIX_VERSION, as a
// deployment might set for its own reasons, doesn't print the version and
// exit instead of running.
func (s *EntrypointSuite) TestVersionNotReadFromEnvironment(c *C) {
	s.setenv(c, application_sample.EnvPrefix()+"_VERSION", "true")
	exitCode, stdOut, _ := s.run(s.config(c)...)
	c.Check(exitCode, Equals, 0)
	c.Check(stdOut, Not(Matches), "(?s).*"+version.Version+".*")
}

func (s *EntrypointSuite) TestUnwritableCPUProfileFails(c *C) {
	args := append(s.config(c), "--cpu-profile",
		"--cpu-profile-output-path="+filepath.Join(s.dir, "missing", "cpu.pprof"))
	exitCode, _, _ := s.run(args...)
	c.Check(exitCode, Equals, 1)
}
