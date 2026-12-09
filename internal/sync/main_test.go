package sync

import (
	"os"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/providertest"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestMain(m *testing.M) {
	providertest.Register()
	testenv.Main(m)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
