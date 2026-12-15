package services

import (
	"testing"

	"flow-ai-workforce/backend/internal/models"
)

func TestCalendarEventValidatesTimesAndGuests(t *testing.T) {
	event := models.CalendarEvent{Title: "Demo meeting", Start: "2026-12-16T10:00:00+07:00", End: "2026-12-16T10:30:00+07:00", Timezone: "Asia/Bangkok", Guests: []string{"guest@example.invalid"}}
	if err := validateCalendarEvent(event); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*models.CalendarEvent){
		func(e *models.CalendarEvent) { e.Start = "2026-12-16T10:00:00Z" },
		func(e *models.CalendarEvent) { e.End = e.Start },
		func(e *models.CalendarEvent) { e.Guests = []string{"guest@example.invalid", "GUEST@example.invalid"} },
		func(e *models.CalendarEvent) { e.Guests = []string{"Guest <guest@example.invalid>"} },
	} {
		invalid := event
		change(&invalid)
		if err := validateCalendarEvent(invalid); err == nil {
			t.Fatal("invalid Calendar event was accepted")
		}
	}
}
