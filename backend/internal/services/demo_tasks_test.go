package services

import (
	"testing"
	"time"
)

func TestRelativeScheduleReplacesStaleRecurringProposal(t *testing.T) {
	now := time.Date(2026, 12, 15, 4, 0, 0, 0, time.UTC)
	input := scheduleProposal{Title: "Morning brief", Kind: "recurring", Cron: "30 9 * * 1-5"}
	delay := requestedScheduleDelay("can u send morning brief in 10second from now")
	proposal, next, err := typedSchedule(input.withRelativeDelay(delay), "Asia/Bangkok", now)
	if err != nil || delay != 10 || proposal.Kind != "once" || proposal.Cron != "" || !next.Equal(now.Add(10*time.Second)) {
		t.Fatalf("expected a one-time 10-second delay, got %+v, %v", proposal, err)
	}
	if requestedScheduleDelay("In one minute, send me a one-time morning brief") != 60 {
		t.Fatal("expected a one-minute delay measured from confirmation")
	}
	if requestedScheduleDelay("Give me my morning brief every weekday at 9:30 AM.") != 0 {
		t.Fatal("weekday schedule was treated as a relative delay")
	}
}
