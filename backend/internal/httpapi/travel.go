package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"supersub/internal/store"
	"supersub/internal/travel"
)

func (s *Server) travelLocation() (*time.Location, error) {
	name := strings.TrimSpace(os.Getenv("TRAVEL_TIMEZONE"))
	if name == "" {
		name = "America/Belize"
	}
	return time.LoadLocation(name)
}

func (s *Server) createTravelEntry(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		RequestID   string  `json:"requestId"`
		Description string  `json:"description"`
		TripGroupID *string `json:"tripGroupId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "invalid JSON"})
		return
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	input.Description = strings.TrimSpace(input.Description)
	if input.RequestID == "" || len(input.RequestID) > 100 {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "requestId is required"})
		return
	}
	if input.Description == "" || len(input.Description) > 5000 {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "travel description must contain 1 to 5000 characters"})
		return
	}
	location, err := s.travelLocation()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "configured travel timezone is invalid"})
		return
	}
	entry := travel.Interpret(input.Description, user.Station, time.Now(), location)
	entry.ID, err = newTravelID()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not create travel entry identifier"})
		return
	}
	entry.UserID = user.ID
	entry.RequestID = input.RequestID
	if input.TripGroupID != nil {
		groupID := strings.TrimSpace(*input.TripGroupID)
		if groupID != "" {
			if _, err := s.repo.FindTripGroup(user.ID, groupID); err != nil {
				writeJSON(w, http.StatusNotFound, envelope{"error": "trip group not found"})
				return
			}
			entry.TripGroupID = &groupID
		}
	}
	refreshTravelState(&entry, location)
	entry.PotentialDuplicate, err = s.repo.HasPotentialDuplicate(entry)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not check for similar travel entries"})
		return
	}
	created, err := s.repo.CreateTravelEntry(entry)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not save travel draft"})
		return
	}
	if created.SourceText != entry.SourceText || !sameOptionalID(created.TripGroupID, entry.TripGroupID) {
		writeJSON(w, http.StatusConflict, envelope{"error": "requestId has already been used for different travel details"})
		return
	}
	created.PotentialDuplicate = entry.PotentialDuplicate
	refreshTravelState(&created, location)
	auditTravel(s.repo, user.ID, "create_travel_draft", created.ID)
	writeJSON(w, http.StatusCreated, envelope{"entry": created})
}

func (s *Server) listTravelEntries(w http.ResponseWriter, r *http.Request, user store.User) {
	entries, err := s.repo.ListTravelEntries(user.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not load travel entries"})
		return
	}
	location, err := s.travelLocation()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "configured travel timezone is invalid"})
		return
	}
	for i := range entries {
		refreshTravelState(&entries[i], location)
	}
	writeJSON(w, http.StatusOK, envelope{"entries": entries})
}

func (s *Server) updateTravelEntry(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		TravelDate       string   `json:"travelDate"`
		ReturnDate       string   `json:"returnDate"`
		DepartureTime    string   `json:"departureTime"`
		ReturnTime       string   `json:"returnTime"`
		DepartureStation string   `json:"departureStation"`
		Destination      string   `json:"destination"`
		Route            string   `json:"route"`
		NatureOfDuties   string   `json:"natureOfDuties"`
		Transportation   string   `json:"transportation"`
		MilesTravelled   *float64 `json:"milesTravelled"`
		TripGroupID      *string  `json:"tripGroupId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "invalid JSON"})
		return
	}
	entry, err := s.repo.FindTravelEntry(user.ID, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, envelope{"error": "travel entry not found"})
		return
	}
	if input.MilesTravelled != nil && *input.MilesTravelled < 0 {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "miles travelled cannot be negative"})
		return
	}
	wasRecorded := entry.Status == "recorded"
	entry.TravelDate = strings.TrimSpace(input.TravelDate)
	entry.ReturnDate = strings.TrimSpace(input.ReturnDate)
	entry.DepartureTime = strings.TrimSpace(input.DepartureTime)
	entry.ReturnTime = strings.TrimSpace(input.ReturnTime)
	entry.DepartureStation = strings.TrimSpace(input.DepartureStation)
	entry.Destination = strings.TrimSpace(input.Destination)
	entry.Route = strings.TrimSpace(input.Route)
	entry.NatureOfDuties = strings.TrimSpace(input.NatureOfDuties)
	entry.Transportation = strings.TrimSpace(input.Transportation)
	entry.MilesTravelled = input.MilesTravelled
	entry.TripGroupID = nil
	if input.TripGroupID != nil {
		groupID := strings.TrimSpace(*input.TripGroupID)
		if groupID != "" {
			if _, err := s.repo.FindTripGroup(user.ID, groupID); err != nil {
				writeJSON(w, http.StatusNotFound, envelope{"error": "trip group not found"})
				return
			}
			entry.TripGroupID = &groupID
		}
	}
	location, err := s.travelLocation()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "configured travel timezone is invalid"})
		return
	}
	if wasRecorded {
		entry.Status = "awaiting_confirmation"
	}
	refreshTravelState(&entry, location)
	entry.PotentialDuplicate, err = s.repo.HasPotentialDuplicate(entry)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not check for similar travel entries"})
		return
	}
	if err := s.repo.UpdateTravelEntry(entry); err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not update travel entry"})
		return
	}
	updated, err := s.repo.FindTravelEntry(user.ID, entry.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not reload travel entry"})
		return
	}
	updated.PotentialDuplicate = entry.PotentialDuplicate
	refreshTravelState(&updated, location)
	auditTravel(s.repo, user.ID, "update_travel_entry", updated.ID)
	writeJSON(w, http.StatusOK, envelope{"entry": updated})
}

func (s *Server) confirmTravelEntry(w http.ResponseWriter, r *http.Request, user store.User) {
	entry, err := s.repo.FindTravelEntry(user.ID, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, envelope{"error": "travel entry not found"})
		return
	}
	if entry.Status == "recorded" {
		writeJSON(w, http.StatusOK, envelope{"entry": entry, "alreadyConfirmed": true})
		return
	}
	location, err := s.travelLocation()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "configured travel timezone is invalid"})
		return
	}
	missing := travel.MissingFields(entry, location)
	if len(missing) > 0 {
		entry.MissingFields = missing
		writeJSON(w, http.StatusUnprocessableEntity, envelope{
			"error": "complete or clarify the highlighted details before confirming",
			"entry": entry, "missingFields": missing,
		})
		return
	}
	if err := travel.CalculateDuration(&entry, location); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, envelope{"error": err.Error()})
		return
	}
	entry.Status = "recorded"
	entry.MissingFields = []string{}
	if err := s.repo.UpdateTravelEntry(entry); err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not confirm travel entry"})
		return
	}
	recorded, err := s.repo.FindTravelEntry(user.ID, entry.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not reload confirmed travel entry"})
		return
	}
	recorded.MissingFields = []string{}
	auditTravel(s.repo, user.ID, "confirm_travel_entry", recorded.ID)
	writeJSON(w, http.StatusOK, envelope{"entry": recorded})
}

func (s *Server) listTripGroups(w http.ResponseWriter, r *http.Request, user store.User) {
	groups, err := s.repo.ListTripGroups(user.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not load trip groups"})
		return
	}
	writeJSON(w, http.StatusOK, envelope{"groups": groups})
}

func (s *Server) createTripGroup(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "invalid JSON"})
		return
	}
	input.Description = strings.TrimSpace(input.Description)
	if input.Description == "" || len(input.Description) > 160 {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "trip name must contain 1 to 160 characters"})
		return
	}
	id, err := newTravelID()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not create trip group identifier"})
		return
	}
	group, err := s.repo.CreateTripGroup(store.TripGroup{
		ID: id, UserID: user.ID, Description: input.Description,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not create trip group"})
		return
	}
	if err := s.repo.Audit(user.ID, "create_trip_group", "trip_group", group.ID, "{}"); err != nil {
		log.Printf("audit trip group creation %s: %v", group.ID, err)
	}
	writeJSON(w, http.StatusCreated, envelope{"group": group})
}

func refreshTravelState(entry *store.TravelEntry, location *time.Location) {
	entry.MissingFields = travel.MissingFields(*entry, location)
	if len(entry.MissingFields) == 0 {
		if err := travel.CalculateDuration(entry, location); err != nil {
			entry.DurationMinutes = nil
			entry.MissingFields = []string{"returnDate"}
			if entry.Status != "recorded" {
				entry.Status = "awaiting_clarification"
			}
			return
		}
		if entry.Status != "recorded" {
			entry.Status = "awaiting_confirmation"
		}
		return
	}
	entry.DurationMinutes = nil
	if entry.Status != "recorded" {
		entry.Status = "awaiting_clarification"
	}
}

func sameOptionalID(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func auditTravel(repo store.Repository, userID, action, entryID string) {
	if err := repo.Audit(userID, action, "travel_entry", entryID, "{}"); err != nil {
		log.Printf("audit travel entry %s (%s): %v", action, entryID, err)
	}
}

func newTravelID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}
