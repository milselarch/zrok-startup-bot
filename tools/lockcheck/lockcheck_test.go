package lockcheck_test

import (
	"testing"

	"github.com/milselarch/zrok-startup-bot/tools/lockcheck"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), lockcheck.Analyzer, "a")
}
