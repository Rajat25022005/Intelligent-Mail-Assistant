package calendar

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
	"golang.org/x/oauth2"
	calapi "google.golang.org/api/calendar/v3"
	"google.golang.org/api/option"
)

// BusyInterval represents an occupied time range returned by FreeBusy.
type BusyInterval struct {
	Start time.Time
	End   time.Time
}

// Client finds open meeting slots and creates events upon approval.
type Client interface {
	FindAvailableSlots(ctx context.Context, date time.Time, duration time.Duration, timezone string, workStartHour, workEndHour int) ([]domain.CalendarSlot, error)
	CreateEvent(ctx context.Context, title, description, attendeeEmail string, slot domain.CalendarSlot) (string, error)
}

// GoogleCalendarClient uses a shared oauth2.TokenSource with proper timezone handling.
type GoogleCalendarClient struct {
	service *calapi.Service
}

// NewGoogleCalendarClient constructs a Google Calendar client sharing Gmail's OAuth token source.
func NewGoogleCalendarClient(ctx context.Context, ts oauth2.TokenSource) (*GoogleCalendarClient, error) {
	svc, err := calapi.NewService(ctx, option.WithTokenSource(ts))
	if err != nil {
		return nil, fmt.Errorf("create google calendar service: %w", err)
	}
	return &GoogleCalendarClient{service: svc}, nil
}

func (c *GoogleCalendarClient) FindAvailableSlots(ctx context.Context, date time.Time, duration time.Duration, timezone string, workStartHour, workEndHour int) ([]domain.CalendarSlot, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
		timezone = "UTC"
	}
	localDate := date.In(loc)
	dayStart := time.Date(localDate.Year(), localDate.Month(), localDate.Day(), workStartHour, 0, 0, 0, loc)
	dayEnd := time.Date(localDate.Year(), localDate.Month(), localDate.Day(), workEndHour, 0, 0, 0, loc)

	resp, err := c.service.Freebusy.Query(&calapi.FreeBusyRequest{
		TimeMin:  dayStart.Format(time.RFC3339),
		TimeMax:  dayEnd.Format(time.RFC3339),
		TimeZone: timezone,
		Items:    []*calapi.FreeBusyRequestItem{{Id: "primary"}},
	}).Context(ctx).Do()
	if err != nil {
		return nil, fmt.Errorf("query calendar freebusy: %w", err)
	}

	var busy []BusyInterval
	if primary, ok := resp.Calendars["primary"]; ok {
		for _, tp := range primary.Busy {
			s, err1 := time.Parse(time.RFC3339, tp.Start)
			e, err2 := time.Parse(time.RFC3339, tp.End)
			if err1 == nil && err2 == nil {
				busy = append(busy, BusyInterval{Start: s.In(loc), End: e.In(loc)})
			}
		}
	}

	return ComputeFreeSlots(dayStart, dayEnd, busy, duration, 15*time.Minute, timezone, 3), nil
}

func (c *GoogleCalendarClient) CreateEvent(ctx context.Context, title, description, attendeeEmail string, slot domain.CalendarSlot) (string, error) {
	ev := &calapi.Event{
		Summary:     title,
		Description: description,
		Start:       &calapi.EventDateTime{DateTime: slot.Start.Format(time.RFC3339), TimeZone: slot.Timezone},
		End:         &calapi.EventDateTime{DateTime: slot.End.Format(time.RFC3339), TimeZone: slot.Timezone},
	}
	if attendeeEmail != "" {
		ev.Attendees = []*calapi.EventAttendee{{Email: attendeeEmail}}
	}
	created, err := c.service.Events.Insert("primary", ev).Context(ctx).Do()
	if err != nil {
		return "", fmt.Errorf("create calendar event: %w", err)
	}
	return created.Id, nil
}

// ComputeFreeSlots finds up to maxSlots available windows inside [dayStart, dayEnd]
// respecting busy intervals and optional buffer time between meetings.
func ComputeFreeSlots(dayStart, dayEnd time.Time, busy []BusyInterval, duration, buffer time.Duration, timezone string, maxSlots int) []domain.CalendarSlot {
	if duration <= 0 || !dayEnd.After(dayStart) {
		return nil
	}
	if maxSlots <= 0 {
		maxSlots = 3
	}

	sorted := make([]BusyInterval, len(busy))
	copy(sorted, busy)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Start.Before(sorted[j].Start)
	})

	cursor := dayStart
	var slots []domain.CalendarSlot
	for _, b := range sorted {
		if b.End.Before(cursor) || b.End.Equal(cursor) {
			continue
		}
		if b.Start.After(cursor) {
			windowEnd := b.Start
			if windowEnd.After(dayEnd) {
				windowEnd = dayEnd
			}
			for !cursor.Add(duration).After(windowEnd) && len(slots) < maxSlots {
				slots = append(slots, domain.CalendarSlot{
					Start:    cursor,
					End:      cursor.Add(duration),
					Timezone: timezone,
				})
				cursor = cursor.Add(duration + buffer)
			}
		}
		next := b.End.Add(buffer)
		if next.After(cursor) {
			cursor = next
		}
		if len(slots) >= maxSlots || !cursor.Before(dayEnd) {
			break
		}
	}

	for len(slots) < maxSlots && !cursor.Add(duration).After(dayEnd) {
		slots = append(slots, domain.CalendarSlot{
			Start:    cursor,
			End:      cursor.Add(duration),
			Timezone: timezone,
		})
		cursor = cursor.Add(duration + buffer)
	}
	return slots
}

// MockCalendarClient returns realistic busy slots for standalone demo and tests.
type MockCalendarClient struct{}

func (MockCalendarClient) FindAvailableSlots(_ context.Context, date time.Time, duration time.Duration, timezone string, workStartHour, workEndHour int) ([]domain.CalendarSlot, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
		timezone = "UTC"
	}
	d := date.In(loc)
	dayStart := time.Date(d.Year(), d.Month(), d.Day(), workStartHour, 0, 0, 0, loc)
	dayEnd := time.Date(d.Year(), d.Month(), d.Day(), workEndHour, 0, 0, 0, loc)
	busy := []BusyInterval{
		{Start: dayStart.Add(time.Hour), End: dayStart.Add(2 * time.Hour)},
		{Start: dayStart.Add(4 * time.Hour), End: dayStart.Add(5 * time.Hour)},
	}
	return ComputeFreeSlots(dayStart, dayEnd, busy, duration, 15*time.Minute, timezone, 3), nil
}

func (MockCalendarClient) CreateEvent(_ context.Context, title, _, _ string, _ domain.CalendarSlot) (string, error) {
	return "mock-event-" + title, nil
}
