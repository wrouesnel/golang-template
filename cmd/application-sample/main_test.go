package main

import (
	"os"
	"testing"

	. "gopkg.in/check.v1"
)

func Test(t *testing.T) { TestingT(t) }

// MainSuite runs main itself, with exit replaced, to check it passes the
// arguments to the entrypoint and exits with its code. Everything else is
// tested through the entrypoint.
type MainSuite struct{}

var _ = Suite(&MainSuite{})

func (s *MainSuite) TestMainExitsWithEntrypointsCode(c *C) {
	savedArgs, savedExit := os.Args, exit
	defer func() { os.Args, exit = savedArgs, savedExit }()

	code := -1
	exit = func(c int) { code = c }
	os.Args = []string{"application-sample", "--no-such-flag"}
	main()
	c.Check(code, Not(Equals), 0)

	os.Args = []string{"application-sample", "--version"}
	main()
	c.Check(code, Equals, 0)
}
