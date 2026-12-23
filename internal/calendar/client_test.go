package calendar

import (
	"testing"
	"time"
)

func TestComputeFreeSlots(t *testing.T) {
	loc := time.UTC
	dayStart := time.Date(2026, 12, 25, 9, 0, 0, 0, loc)
	dayEnd := time.Date(2026, 12, 25, 13, 0, 0, 0, loc)
	busy := []BusyInterval{
		{Start: dayStart.Add(30 * time.Minute), End: dayStart.Add(90 * time.Minute)}, // 09:30-10:30
		{Start: dayStart.Add(2 * time.Hour), End: dayStart.Add(3 * time.Hour)},      // 11:00-12:00
	}

	slots := ComputeFreeSlots(dayStart, dayEnd, busy, 30*time.Minute, 15*time.Minute, "UTC", 3)
	if len(slots) != 2 {
		t.Fatalf("expected 2 non-overlapping slots, got %d: %+v", len(slots), slots)
	}
	if !slots[0].Start.Equal(dayStart) {
		t.Fatalf("expected first slot at 09:00, got %s", slots[0].Start)
	}
	expectedSecond := dayStart.Add(3*time.Hour + 15*time.Minute) // 12:15 (after 12:00 + 15m buffer)
	if !slots[1].Start.Equal(expectedSecond) {
		t.Fatalf("expected second slot at %s, got %s", expectedSecond, slots[1].Start)
	}
}
