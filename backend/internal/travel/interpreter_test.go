package travel

import (
	"reflect"
	"testing"
	"time"
)

func TestInterpretCompleteBelizeTravelDescription(t *testing.T) {
	location, err := time.LoadLocation("America/Belize")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.November, 24, 14, 0, 0, 0, location)
	entry := Interpret(
		"I travelled to Belize City on November 21st, from 8 AM until 8 PM. I attended an education technology meeting.",
		"Belmopan", now, location)

	if entry.TravelDate != "2026-11-21" {
		t.Errorf("travel date = %q, want 2026-11-21", entry.TravelDate)
	}
	if entry.DepartureTime != "08:00" || entry.ReturnTime != "20:00" {
		t.Errorf("times = %q to %q, want 08:00 to 20:00", entry.DepartureTime, entry.ReturnTime)
	}
	if entry.Destination != "Belize City" {
		t.Errorf("destination = %q, want Belize City", entry.Destination)
	}
	if entry.NatureOfDuties != "an education technology meeting" {
		t.Errorf("duties = %q", entry.NatureOfDuties)
	}
	if entry.DepartureStation != "Belmopan" {
		t.Errorf("station = %q, want profile station Belmopan", entry.DepartureStation)
	}
	if missing := MissingFields(entry, location); len(missing) != 0 {
		t.Errorf("unexpected missing fields: %v", missing)
	}
	if err := CalculateDuration(&entry, location); err != nil {
		t.Fatal(err)
	}
	if entry.DurationMinutes == nil || *entry.DurationMinutes != 12*60 {
		t.Errorf("duration = %v, want 720 minutes", entry.DurationMinutes)
	}
}

func TestInterpretRelativeDateAndClarifiesMissingDetails(t *testing.T) {
	location, err := time.LoadLocation("America/Belize")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.November, 24, 0, 15, 0, 0, location)
	entry := Interpret("Travelled to Punta Gorda yesterday for official duties.", "Belmopan", now, location)
	if entry.TravelDate != "2026-11-23" {
		t.Errorf("travel date = %q, want 2026-11-23", entry.TravelDate)
	}
	if entry.Destination != "Punta Gorda" {
		t.Errorf("destination = %q, want Punta Gorda", entry.Destination)
	}
	want := []string{"departureTime", "returnTime"}
	if missing := MissingFields(entry, location); !reflect.DeepEqual(missing, want) {
		t.Errorf("missing fields = %v, want %v", missing, want)
	}
}

func TestOvernightTravelRequiresReturnDateWhenReturnTimePrecedesDeparture(t *testing.T) {
	location, err := time.LoadLocation("America/Belize")
	if err != nil {
		t.Fatal(err)
	}

	entry := Interpret("Travel to Dangriga on 2026-11-21 from 8 PM until 6 AM for a workshop.",
		"Belmopan", time.Date(2026, 11, 24, 0, 0, 0, 0, location), location)
	if entry.Destination != "Dangriga" {
		t.Fatalf("destination = %q", entry.Destination)
	}
	missing := MissingFields(entry, location)
	if !reflect.DeepEqual(missing, []string{"returnDate"}) {
		t.Errorf("missing fields = %v, want returnDate clarification", missing)
	}
	entry.ReturnDate = "2026-11-22"
	if missing := MissingFields(entry, location); len(missing) != 0 {
		t.Errorf("unexpected missing fields after return date provided: %v", missing)
	}
	if err := CalculateDuration(&entry, location); err != nil {
		t.Fatal(err)
	}
	if entry.DurationMinutes == nil || *entry.DurationMinutes != 10*60 {
		t.Errorf("duration = %v, want 600 minutes", entry.DurationMinutes)
	}
}

func TestInterpretClockTimesAndRejectsAmbiguousDayOnly(t *testing.T) {
	location, err := time.LoadLocation("America/Belize")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.November, 24, 0, 0, 0, 0, location)
	entry := Interpret(
		"Travel to Dangriga on 2026-11-21 from 20:30 until 23:15 for a community meeting.",
		"Belmopan", now, location)
	if entry.TravelDate != "2026-11-21" || entry.DepartureTime != "20:30" || entry.ReturnTime != "23:15" {
		t.Errorf("parsed date/time = %s, %s to %s", entry.TravelDate, entry.DepartureTime, entry.ReturnTime)
	}
	ambiguous := Interpret("I travelled on the 21st from 8 AM until 8 PM to Belize City for a meeting.",
		"Belmopan", now, location)
	if ambiguous.TravelDate != "" {
		t.Errorf("ambiguous day-only date should not be inferred, got %q", ambiguous.TravelDate)
	}
}
