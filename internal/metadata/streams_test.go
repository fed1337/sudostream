package metadata

import (
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestProbeFreshness(t *testing.T) {
	t.Parallel()
	allure.Test(t, "Probe freshness compares both file size and PostgreSQL timestamp", func(a *allure.Context) {
		stamp := time.Unix(123, 456000)
		size := int64(100)
		row := Row{FileMtime: &stamp, FileSize: &size, ProbedAt: &stamp}
		if !row.matchesProbe(stamp.Add(time.Nanosecond), size) || row.matchesProbe(stamp.Add(time.Microsecond), size) || row.matchesProbe(stamp, size+1) {
			a.T().Fatal("incorrect probe freshness")
		}
		row.ProbedAt = nil
		if row.matchesProbe(stamp, size) {
			a.T().Fatal("accepted unprobed row")
		}
	})
}
