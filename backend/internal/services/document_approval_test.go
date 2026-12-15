package services

import (
	"errors"
	"testing"

	"flow-ai-workforce/backend/internal/models"
)

func TestDocumentReplacementUsesUTF16AndRequiresUniqueMatch(t *testing.T) {
	edit := models.DocumentEdit{ExactText: "old", Replacement: "new"}
	start, end, expected, err := documentReplacement("A\U0001F4C4 old\n", edit)
	if err != nil || start != 5 || end != 8 || expected != "A\U0001F4C4 new\n" {
		t.Fatalf("replacement range %d:%d, got %q, err %v", start, end, expected, err)
	}
	for _, body := range []string{"old old\n", "changed\n", "aaa\n"} {
		if body == "aaa\n" {
			edit.ExactText = "aa"
		}
		if _, _, _, err := documentReplacement(body, edit); !errors.Is(err, ErrGoogleEdit) {
			t.Fatalf("expected rejection for %q, got %v", body, err)
		}
	}
}

func TestCalendarSuggestionForMeetingTimeEdit(t *testing.T) {
	edit := models.DocumentEdit{ExactText: "10 AM", Replacement: "11 AM"}
	if got := calendarSuggestionForEdit("The review starts at 10 AM.\n", edit); got != "Would you like to add this to Google Calendar at 11 AM? Tell me the date and how long it should last." {
		t.Fatalf("unexpected suggestion: %q", got)
	}
	if got := calendarSuggestionForEdit("The shop opens at 10 AM.\n", edit); got != "" {
		t.Fatalf("unexpected suggestion for business hours: %q", got)
	}
}
