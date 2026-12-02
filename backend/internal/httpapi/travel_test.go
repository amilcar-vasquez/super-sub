package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	_ "modernc.org/sqlite"

	"supersub/internal/auth"
	"supersub/internal/store"
)

func TestTravelEntryConfirmationIsIdempotentAndOwnerScoped(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	repo, err := store.NewSQLite(db)
	if err != nil {
		t.Fatal(err)
	}
	owner := store.User{
		ID: "officer-1", FullName: "Officer One", Email: "one@example.test",
		Role: store.RoleOfficer, Station: "Belmopan", IsActive: true,
	}
	other := store.User{
		ID: "officer-2", FullName: "Officer Two", Email: "two@example.test",
		Role: store.RoleOfficer, Station: "Punta Gorda", IsActive: true,
	}
	for _, user := range []store.User{owner, other} {
		if err := repo.CreateUser(user, "test-password-hash"); err != nil {
			t.Fatal(err)
		}
	}
	sessions := auth.NewSessions("test-session-secret")
	ownerToken, err := sessions.Create(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := sessions.Create(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	server := New(repo, sessions)

	createRequest := httptest.NewRequest(http.MethodPost, "/api/travel/entries",
		bytes.NewBufferString(`{"requestId":"request-one","description":"I travelled to Belize City on November 21st, from 8 AM until 8 PM. I attended an education technology meeting."}`))
	createRequest.AddCookie(&http.Cookie{Name: "session", Value: ownerToken})
	createResponse := httptest.NewRecorder()
	server.ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", createResponse.Code, createResponse.Body.String())
	}
	var created struct {
		Entry store.TravelEntry `json:"entry"`
	}
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Entry.Status != "awaiting_confirmation" {
		t.Fatalf("status = %q, want awaiting_confirmation", created.Entry.Status)
	}

	retryCreateRequest := httptest.NewRequest(http.MethodPost, "/api/travel/entries",
		bytes.NewBufferString(`{"requestId":"request-one","description":"I travelled to Belize City on November 21st, from 8 AM until 8 PM. I attended an education technology meeting."}`))
	retryCreateRequest.AddCookie(&http.Cookie{Name: "session", Value: ownerToken})
	retryCreateResponse := httptest.NewRecorder()
	server.ServeHTTP(retryCreateResponse, retryCreateRequest)
	var retried struct {
		Entry store.TravelEntry `json:"entry"`
	}
	if err := json.Unmarshal(retryCreateResponse.Body.Bytes(), &retried); err != nil {
		t.Fatal(err)
	}
	if retried.Entry.ID != created.Entry.ID {
		t.Fatalf("idempotent create returned ID %q, want %q", retried.Entry.ID, created.Entry.ID)
	}
	changedRetry := httptest.NewRequest(http.MethodPost, "/api/travel/entries",
		bytes.NewBufferString(`{"requestId":"request-one","description":"A different trip description."}`))
	changedRetry.AddCookie(&http.Cookie{Name: "session", Value: ownerToken})
	changedRetryResponse := httptest.NewRecorder()
	server.ServeHTTP(changedRetryResponse, changedRetry)
	if changedRetryResponse.Code != http.StatusConflict {
		t.Fatalf("changed request body status = %d, want 409", changedRetryResponse.Code)
	}

	duplicateRequest := httptest.NewRequest(http.MethodPost, "/api/travel/entries",
		bytes.NewBufferString(`{"requestId":"request-two","description":"I travelled to Belize City on November 21st, from 8 AM until 8 PM. I attended an education technology meeting."}`))
	duplicateRequest.AddCookie(&http.Cookie{Name: "session", Value: ownerToken})
	duplicateResponse := httptest.NewRecorder()
	server.ServeHTTP(duplicateResponse, duplicateRequest)
	var potentialDuplicate struct {
		Entry store.TravelEntry `json:"entry"`
	}
	if err := json.Unmarshal(duplicateResponse.Body.Bytes(), &potentialDuplicate); err != nil {
		t.Fatal(err)
	}
	if !potentialDuplicate.Entry.PotentialDuplicate {
		t.Fatal("expected similar travel record to be flagged as a possible duplicate")
	}

	confirm := func() *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/api/travel/entries/"+created.Entry.ID+"/confirm", nil)
		request.AddCookie(&http.Cookie{Name: "session", Value: ownerToken})
		response := httptest.NewRecorder()
		server.ServeHTTP(response, request)
		return response
	}
	first := confirm()
	if first.Code != http.StatusOK {
		t.Fatalf("confirm status = %d, body=%s", first.Code, first.Body.String())
	}
	var confirmed struct {
		Entry store.TravelEntry `json:"entry"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &confirmed); err != nil {
		t.Fatal(err)
	}
	if confirmed.Entry.Status != "recorded" || confirmed.Entry.DurationMinutes == nil || *confirmed.Entry.DurationMinutes != 720 {
		t.Fatalf("unexpected confirmed entry: %+v", confirmed.Entry)
	}

	retry := confirm()
	if retry.Code != http.StatusOK {
		t.Fatalf("repeated confirm status = %d", retry.Code)
	}
	var repeated map[string]interface{}
	if err := json.Unmarshal(retry.Body.Bytes(), &repeated); err != nil {
		t.Fatal(err)
	}
	if repeated["alreadyConfirmed"] != true {
		t.Fatalf("repeated confirmation response = %v", repeated)
	}

	correctionRequest := httptest.NewRequest(http.MethodPatch, "/api/travel/entries/"+created.Entry.ID,
		bytes.NewBufferString(`{"travelDate":"2026-11-21","returnDate":"","departureTime":"08:00","returnTime":"21:00","departureStation":"Belmopan","destination":"Belize City","route":"","natureOfDuties":"Education technology meeting","transportation":"","milesTravelled":null}`))
	correctionRequest.AddCookie(&http.Cookie{Name: "session", Value: ownerToken})
	correctionResponse := httptest.NewRecorder()
	server.ServeHTTP(correctionResponse, correctionRequest)
	if correctionResponse.Code != http.StatusOK {
		t.Fatalf("correction status = %d, body=%s", correctionResponse.Code, correctionResponse.Body.String())
	}
	var corrected struct {
		Entry store.TravelEntry `json:"entry"`
	}
	if err := json.Unmarshal(correctionResponse.Body.Bytes(), &corrected); err != nil {
		t.Fatal(err)
	}
	if corrected.Entry.Status != "awaiting_confirmation" || corrected.Entry.ReturnTime != "21:00" {
		t.Fatalf("correction should update same entry and require confirmation: %+v", corrected.Entry)
	}

	foreignRequest := httptest.NewRequest(http.MethodPatch, "/api/travel/entries/"+created.Entry.ID,
		bytes.NewBufferString(`{}`))
	foreignRequest.AddCookie(&http.Cookie{Name: "session", Value: otherToken})
	foreignResponse := httptest.NewRecorder()
	server.ServeHTTP(foreignResponse, foreignRequest)
	if foreignResponse.Code != http.StatusNotFound {
		t.Fatalf("foreign owner update status = %d, want 404", foreignResponse.Code)
	}
}

func TestTravelEntryRequiresClarificationBeforeConfirmation(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	repo, err := store.NewSQLite(db)
	if err != nil {
		t.Fatal(err)
	}
	user := store.User{ID: "officer-1", FullName: "Officer", Email: "officer@example.test", Role: store.RoleOfficer, IsActive: true}
	if err := repo.CreateUser(user, "test-password-hash"); err != nil {
		t.Fatal(err)
	}
	sessions := auth.NewSessions("test-session-secret")
	token, err := sessions.Create(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	server := New(repo, sessions)
	request := httptest.NewRequest(http.MethodPost, "/api/travel/entries",
		bytes.NewBufferString(`{"requestId":"request-missing","description":"I travelled to Punta Gorda yesterday for official duties."}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: token})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", response.Code, response.Body.String())
	}
	var result struct {
		Entry store.TravelEntry `json:"entry"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Entry.Status != "awaiting_clarification" || len(result.Entry.MissingFields) == 0 {
		t.Fatalf("entry should await clarification: %+v", result.Entry)
	}

	confirmRequest := httptest.NewRequest(http.MethodPost, "/api/travel/entries/"+result.Entry.ID+"/confirm", nil)
	confirmRequest.AddCookie(&http.Cookie{Name: "session", Value: token})
	confirmResponse := httptest.NewRecorder()
	server.ServeHTTP(confirmResponse, confirmRequest)
	if confirmResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("confirm status = %d, want 422", confirmResponse.Code)
	}
}

func TestTripGroupKeepsDailyEntriesTogetherAndIsOwnerScoped(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	repo, err := store.NewSQLite(db)
	if err != nil {
		t.Fatal(err)
	}
	owner := store.User{ID: "owner", FullName: "Owner", Email: "owner@example.test", Role: store.RoleOfficer, Station: "Belmopan", IsActive: true}
	other := store.User{ID: "other", FullName: "Other", Email: "other@example.test", Role: store.RoleOfficer, Station: "Belmopan", IsActive: true}
	for _, user := range []store.User{owner, other} {
		if err := repo.CreateUser(user, "test-password-hash"); err != nil {
			t.Fatal(err)
		}
	}
	sessions := auth.NewSessions("test-session-secret")
	ownerToken, err := sessions.Create(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := sessions.Create(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	server := New(repo, sessions)

	groupRequest := httptest.NewRequest(http.MethodPost, "/api/travel/groups",
		bytes.NewBufferString(`{"description":"Belize City education meetings"}`))
	groupRequest.AddCookie(&http.Cookie{Name: "session", Value: ownerToken})
	groupResponse := httptest.NewRecorder()
	server.ServeHTTP(groupResponse, groupRequest)
	if groupResponse.Code != http.StatusCreated {
		t.Fatalf("group create status=%d body=%s", groupResponse.Code, groupResponse.Body.String())
	}
	var groupResult struct {
		Group store.TripGroup `json:"group"`
	}
	if err := json.Unmarshal(groupResponse.Body.Bytes(), &groupResult); err != nil {
		t.Fatal(err)
	}

	createDailyEntry := func(userToken, requestID, date string) *httptest.ResponseRecorder {
		body := `{"requestId":"` + requestID + `","tripGroupId":"` + groupResult.Group.ID +
			`","description":"I travelled to Belize City on ` + date +
			` from 8 AM until 8 PM for an education technology meeting."}`
		request := httptest.NewRequest(http.MethodPost, "/api/travel/entries", bytes.NewBufferString(body))
		request.AddCookie(&http.Cookie{Name: "session", Value: userToken})
		response := httptest.NewRecorder()
		server.ServeHTTP(response, request)
		return response
	}
	var first store.TravelEntry
	for i, date := range []string{"2026-11-21", "2026-11-22"} {
		response := createDailyEntry(ownerToken, "daily-"+date, date)
		if response.Code != http.StatusCreated {
			t.Fatalf("daily entry create status=%d body=%s", response.Code, response.Body.String())
		}
		var result struct {
			Entry store.TravelEntry `json:"entry"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Entry.TripGroupID == nil || *result.Entry.TripGroupID != groupResult.Group.ID {
			t.Fatalf("daily entry not assigned to group: %+v", result.Entry)
		}
		if i == 0 {
			first = result.Entry
		}
	}

	group, err := repo.FindTripGroup(owner.ID, groupResult.Group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if group.StartDate != "2026-11-21" || group.EndDate != "2026-11-22" {
		t.Fatalf("group date range = %s to %s", group.StartDate, group.EndDate)
	}

	foreignEntry := createDailyEntry(otherToken, "other-entry", "2026-11-23")
	if foreignEntry.Code != http.StatusNotFound {
		t.Fatalf("cross-user group assignment status=%d, want 404", foreignEntry.Code)
	}
	otherGroups, err := repo.ListTripGroups(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(otherGroups) != 0 {
		t.Fatalf("other user can see %d trip groups", len(otherGroups))
	}

	first.UserID = owner.ID
	first.TripGroupID = nil
	if err := repo.UpdateTravelEntry(first); err != nil {
		t.Fatal(err)
	}
	group, err = repo.FindTripGroup(owner.ID, groupResult.Group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if group.StartDate != "2026-11-22" || group.EndDate != "2026-11-22" {
		t.Fatalf("group dates not recalculated after unlink: %s to %s", group.StartDate, group.EndDate)
	}
}
