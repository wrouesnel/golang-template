package application_sample_test

import (
	"testing"

	. "gopkg.in/check.v1"
)

// Test hooks go-check into go test. go-check's suites are registered globally,
// so a package's test binary needs this hook exactly once: here, and not in
// every file, nor again in the package's internal (_internal_test.go) tests,
// whose suites it runs too.
func Test(t *testing.T) { TestingT(t) }
