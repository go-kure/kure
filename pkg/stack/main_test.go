package stack_test

import (
	"os"
	"testing"

	"github.com/go-kure/kure/internal/kuretest"
)

// The tests here generate bootstraps through the Flux engine, so they run with
// downloads refused (go-kure/kure#1495).
func TestMain(m *testing.M) {
	os.Exit(kuretest.RunOffline(m.Run))
}
