package store

import (
	"database/sql"
	"strings"
	"time"
)

func (s *SQLite) CreateTravelEntry(entry TravelEntry) (TravelEntry, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	entry.CreatedAt = time.Now().UTC()
	entry.UpdatedAt = entry.CreatedAt
	if entry.TripGroupID != nil {
		var count int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM trip_groups WHERE id=? AND user_id=?`,
			*entry.TripGroupID, entry.UserID).Scan(&count); err != nil {
			return TravelEntry{}, err
		}
		if count == 0 {
			return TravelEntry{}, ErrNotFound
		}
	}
	_, err := s.db.Exec(`
INSERT INTO travel_entries (
 id,user_id,request_id,trip_group_id,source_text,travel_date,return_date,departure_time,
 return_time,departure_station,destination,route,nature_of_duties,
 transportation,miles_travelled,duration_minutes,status,created_at,updated_at
) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		entry.ID, entry.UserID, entry.RequestID, entry.TripGroupID, entry.SourceText, entry.TravelDate,
		entry.ReturnDate, entry.DepartureTime, entry.ReturnTime, entry.DepartureStation,
		entry.Destination, entry.Route, entry.NatureOfDuties, entry.Transportation,
		entry.MilesTravelled, entry.DurationMinutes, entry.Status, now, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return s.FindTravelEntryByRequestID(entry.UserID, entry.RequestID)
		}
		return TravelEntry{}, err
	}
	if entry.TripGroupID != nil {
		if err := refreshTripGroupDatesTx(s.db, *entry.TripGroupID); err != nil {
			return TravelEntry{}, err
		}
	}
	return s.FindTravelEntry(entry.UserID, entry.ID)
}

func (s *SQLite) FindTravelEntryByRequestID(userID, requestID string) (TravelEntry, error) {
	entry, err := scanTravelEntry(s.db.QueryRow(travelEntrySelect+` WHERE user_id=? AND request_id=?`, userID, requestID))
	if err == sql.ErrNoRows {
		return TravelEntry{}, ErrNotFound
	}
	return entry, err
}

func (s *SQLite) ListTravelEntries(userID string) ([]TravelEntry, error) {
	rows, err := s.db.Query(travelEntrySelect+` WHERE user_id=? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []TravelEntry{}
	for rows.Next() {
		entry, err := scanTravelEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *SQLite) FindTravelEntry(userID, entryID string) (TravelEntry, error) {
	entry, err := scanTravelEntry(s.db.QueryRow(travelEntrySelect+` WHERE user_id=? AND id=?`, userID, entryID))
	if err == sql.ErrNoRows {
		return TravelEntry{}, ErrNotFound
	}
	return entry, err
}

func (s *SQLite) UpdateTravelEntry(entry TravelEntry) error {
	entry.UpdatedAt = time.Now().UTC()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var oldGroup sql.NullString
	err = tx.QueryRow(`SELECT trip_group_id FROM travel_entries WHERE user_id=? AND id=?`,
		entry.UserID, entry.ID).Scan(&oldGroup)
	if err == sql.ErrNoRows {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if entry.TripGroupID != nil {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM trip_groups WHERE id=? AND user_id=?`,
			*entry.TripGroupID, entry.UserID).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			return ErrNotFound
		}
	}
	result, err := tx.Exec(`
UPDATE travel_entries SET source_text=?,travel_date=?,return_date=?,departure_time=?,
 return_time=?,departure_station=?,destination=?,route=?,nature_of_duties=?,
 transportation=?,miles_travelled=?,duration_minutes=?,status=?,updated_at=?,trip_group_id=?
WHERE user_id=? AND id=?`,
		entry.SourceText, entry.TravelDate, entry.ReturnDate, entry.DepartureTime,
		entry.ReturnTime, entry.DepartureStation, entry.Destination, entry.Route,
		entry.NatureOfDuties, entry.Transportation, entry.MilesTravelled,
		entry.DurationMinutes, entry.Status, entry.UpdatedAt.Format(time.RFC3339Nano), entry.TripGroupID,
		entry.UserID, entry.ID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	if oldGroup.Valid {
		if err := refreshTripGroupDatesTx(tx, oldGroup.String); err != nil {
			return err
		}
	}
	if entry.TripGroupID != nil && (!oldGroup.Valid || oldGroup.String != *entry.TripGroupID) {
		if err := refreshTripGroupDatesTx(tx, *entry.TripGroupID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLite) HasPotentialDuplicate(entry TravelEntry) (bool, error) {
	if entry.TravelDate == "" || entry.Destination == "" ||
		entry.DepartureTime == "" || entry.ReturnTime == "" {
		return false, nil
	}
	var exists int
	err := s.db.QueryRow(`
SELECT EXISTS(
 SELECT 1 FROM travel_entries
 WHERE user_id=? AND request_id<>? AND travel_date=? AND lower(destination)=lower(?)
   AND departure_time=? AND return_time=?
)`, entry.UserID, entry.RequestID, entry.TravelDate, entry.Destination,
		entry.DepartureTime, entry.ReturnTime).Scan(&exists)
	return exists == 1, err
}

const travelEntrySelect = `
SELECT id,user_id,request_id,trip_group_id,source_text,travel_date,return_date,departure_time,
 return_time,departure_station,destination,route,nature_of_duties,transportation,
 miles_travelled,duration_minutes,status,created_at,updated_at
FROM travel_entries`

type scanner interface {
	Scan(dest ...any) error
}

func scanTravelEntry(row scanner) (TravelEntry, error) {
	var entry TravelEntry
	var miles sql.NullFloat64
	var duration sql.NullInt64
	var tripGroupID sql.NullString
	var created, updated string
	err := row.Scan(&entry.ID, &entry.UserID, &entry.RequestID, &tripGroupID, &entry.SourceText,
		&entry.TravelDate, &entry.ReturnDate, &entry.DepartureTime, &entry.ReturnTime,
		&entry.DepartureStation, &entry.Destination, &entry.Route, &entry.NatureOfDuties,
		&entry.Transportation, &miles, &duration, &entry.Status, &created, &updated)
	if err != nil {
		return TravelEntry{}, err
	}
	if miles.Valid {
		entry.MilesTravelled = &miles.Float64
	}
	if tripGroupID.Valid {
		entry.TripGroupID = &tripGroupID.String
	}
	if duration.Valid {
		value := int(duration.Int64)
		entry.DurationMinutes = &value
	}

	entry.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return TravelEntry{}, err
	}
	entry.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated)
	if err != nil {
		return TravelEntry{}, err
	}
	entry.MissingFields = []string{}
	return entry, nil
}

type execQueryer interface {
	Exec(query string, args ...any) (sql.Result, error)
	QueryRow(query string, args ...any) *sql.Row
}

func refreshTripGroupDatesTx(db execQueryer, groupID string) error {
	_, err := db.Exec(`
UPDATE trip_groups
SET start_date=COALESCE((SELECT MIN(travel_date) FROM travel_entries WHERE trip_group_id=? AND travel_date<>''),''),
    end_date=COALESCE((SELECT MAX(CASE WHEN return_date>travel_date THEN return_date ELSE travel_date END)
                       FROM travel_entries WHERE trip_group_id=? AND travel_date<>''),'')
WHERE id=?`, groupID, groupID, groupID)
	return err
}
