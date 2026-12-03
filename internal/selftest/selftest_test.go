package selftest

import (
	"strings"
	"testing"
)

func TestCheckerCountsFailures(t *testing.T) {
	c := &Checker{}
	c.Check("ok", true, "")
	c.Check("bad", false, "boom")
	if c.Pass != 1 || c.Fail != 1 {
		t.Fatalf("pass=%d fail=%d", c.Pass, c.Fail)
	}
	var sb strings.Builder
	c.Report(&sb)
	if !strings.Contains(sb.String(), "RESULT FAIL pass=1 fail=1") {
		t.Fatalf("report = %q", sb.String())
	}
}
