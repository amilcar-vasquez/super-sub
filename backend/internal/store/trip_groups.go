package store

import (
	"database/sql"
	"time"
)

func (s *SQLite) CreateTripGroup(group TripGroup) (TripGroup, error) {
	group.CreatedAt = time.Now().UTC()
	_, err := s.db.Exec(`
INSERT INTO trip_groups (id,user_id,description,created_at)
VALUES (?,?,?,?)`, group.ID, group.UserID, group.Description, group.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return TripGroup{}, err
	}
	return s.FindTripGroup(group.UserID, group.ID)
}

func (s *SQLite) ListTripGroups(userID string) ([]TripGroup, error) {
	rows, err := s.db.Query(`
SELECT id,user_id,description,start_date,end_date,created_at
FROM trip_groups WHERE user_id=? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := []TripGroup{}
	for rows.Next() {
		group, err := scanTripGroup(rows)
		if err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

func (s *SQLite) FindTripGroup(userID, groupID string) (TripGroup, error) {
	group, err := scanTripGroup(s.db.QueryRow(`
SELECT id,user_id,description,start_date,end_date,created_at
FROM trip_groups WHERE user_id=? AND id=?`, userID, groupID))
	if err == sql.ErrNoRows {
		return TripGroup{}, ErrNotFound
	}
	return group, err
}

func scanTripGroup(row scanner) (TripGroup, error) {
	var group TripGroup
	var created string
	err := row.Scan(&group.ID, &group.UserID, &group.Description,
		&group.StartDate, &group.EndDate, &created)
	if err != nil {
		return TripGroup{}, err
	}
	group.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	return group, err
}
