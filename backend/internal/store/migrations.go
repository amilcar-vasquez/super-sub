package store

import "database/sql"

func (s *SQLite) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS users (
 id TEXT PRIMARY KEY,
 full_name TEXT NOT NULL,
 email TEXT NOT NULL UNIQUE,
 password_hash TEXT NOT NULL,
 role TEXT NOT NULL CHECK(role IN ('officer','supervisor','administrator')),
 office TEXT NOT NULL DEFAULT '',
 social_security_number TEXT NOT NULL DEFAULT '',
 station TEXT NOT NULL DEFAULT '',
 salary_per_annum REAL,
 contact_information TEXT NOT NULL DEFAULT '',
 supervisor_id TEXT,
 is_active INTEGER NOT NULL DEFAULT 1,
 created_at TEXT NOT NULL,
 FOREIGN KEY(supervisor_id) REFERENCES users(id)
);
CREATE INDEX IF NOT EXISTS idx_users_supervisor ON users(supervisor_id);

CREATE TABLE IF NOT EXISTS trip_groups (
 id TEXT PRIMARY KEY,
 user_id TEXT NOT NULL,
 description TEXT NOT NULL,
 start_date TEXT NOT NULL DEFAULT '',
 end_date TEXT NOT NULL DEFAULT '',
 created_at TEXT NOT NULL,
 FOREIGN KEY(user_id) REFERENCES users(id)
);
CREATE INDEX IF NOT EXISTS idx_trip_groups_user ON trip_groups(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS audit_logs (
 id TEXT PRIMARY KEY,
 user_id TEXT,
 action TEXT NOT NULL,
 entity_type TEXT NOT NULL,
 entity_id TEXT NOT NULL,
 changes TEXT NOT NULL,
 created_at TEXT NOT NULL,
 FOREIGN KEY(user_id) REFERENCES users(id)
);

CREATE TABLE IF NOT EXISTS travel_entries (
 id TEXT PRIMARY KEY,
 user_id TEXT NOT NULL,
 request_id TEXT NOT NULL,
 trip_group_id TEXT,
 source_text TEXT NOT NULL DEFAULT '',
 travel_date TEXT NOT NULL DEFAULT '',
 return_date TEXT NOT NULL DEFAULT '',
 departure_time TEXT NOT NULL DEFAULT '',
 return_time TEXT NOT NULL DEFAULT '',
 departure_station TEXT NOT NULL DEFAULT '',
 destination TEXT NOT NULL DEFAULT '',
 route TEXT NOT NULL DEFAULT '',
 nature_of_duties TEXT NOT NULL DEFAULT '',
 transportation TEXT NOT NULL DEFAULT '',
 miles_travelled REAL,
 duration_minutes INTEGER,
 status TEXT NOT NULL CHECK(status IN ('awaiting_clarification','awaiting_confirmation','recorded')),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 UNIQUE(user_id, request_id),
 FOREIGN KEY(user_id) REFERENCES users(id),
 FOREIGN KEY(trip_group_id) REFERENCES trip_groups(id)
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	hasGroupColumn := false
	rows, err := s.db.Query(`PRAGMA table_info(travel_entries)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid int
		var name, columnType string
		var notNull, primaryKey int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == "trip_group_id" {
			hasGroupColumn = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !hasGroupColumn {
		if _, err := s.db.Exec(`ALTER TABLE travel_entries ADD COLUMN trip_group_id TEXT REFERENCES trip_groups(id)`); err != nil {
			return err
		}
	}
	_, err = s.db.Exec(`
CREATE INDEX IF NOT EXISTS idx_travel_entries_user_date ON travel_entries(user_id, travel_date DESC);
CREATE INDEX IF NOT EXISTS idx_travel_entries_user_status ON travel_entries(user_id, status);
CREATE INDEX IF NOT EXISTS idx_travel_entries_trip_group ON travel_entries(trip_group_id);`)
	return err
}

var _ *sql.DB
