package brazildate

import (
	"testing"
	"time"
)

func TestBrazilDayBeforeUTCMidnight(t *testing.T) {
	now := time.Date(2026, 1, 2, 1, 0, 0, 0, time.UTC)
	if got := At(now).Format("2006-01-02"); got != "2026-01-01" {
		t.Fatal(got)
	}
}
