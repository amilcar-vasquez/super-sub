package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"strings"
	"time"
)

func (s *SQLite) UserCount() (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count)
	return count, err
}

func (s *SQLite) CreateUser(user User, passwordHash string) error {
	_, err := s.db.Exec(`
INSERT INTO users (
 id, full_name, email, password_hash, role, office,
 social_security_number, station, salary_per_annum,
 contact_information, supervisor_id, is_active, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.FullName, strings.ToLower(strings.TrimSpace(user.Email)),
		passwordHash, user.Role, user.Office, user.SocialSecurityNumber,
		user.Station, user.SalaryPerAnnum, user.ContactInformation,
		user.SupervisorID, boolInt(user.IsActive), time.Now().UTC().Format(time.RFC3339))
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrConflict
	}
	return err
}

func (s *SQLite) FindUserByEmail(email string) (User, string, error) {
	var user User
	var hash string
	var active int
	var supervisor sql.NullString
	var created string
	err := s.db.QueryRow(`
SELECT id, full_name, email, password_hash, role, office,
       COALESCE(station,''), COALESCE(salary_per_annum,0),
       COALESCE(contact_information,''), supervisor_id, is_active, created_at
FROM users WHERE email = ?`, strings.ToLower(strings.TrimSpace(email))).Scan(
		&user.ID, &user.FullName, &user.Email, &hash, &user.Role, &user.Office,
		&user.Station, &user.SalaryPerAnnum, &user.ContactInformation,
		&supervisor, &active, &created)
	if err == sql.ErrNoRows {
		return User{}, "", ErrNotFound
	}
	if err != nil {
		return User{}, "", err
	}
	if supervisor.Valid {
		user.SupervisorID = &supervisor.String
	}
	user.IsActive = active == 1
	user.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return user, hash, nil
}

func (s *SQLite) FindUserByID(id string) (User, error) {
	user, _, err := s.findByID(id)
	return user, err
}

func (s *SQLite) findByID(id string) (User, string, error) {
	var user User
	var hash string
	var active int
	var supervisor sql.NullString
	var created string
	err := s.db.QueryRow(`
SELECT id, full_name, email, password_hash, role, office,
       COALESCE(station,''), COALESCE(salary_per_annum,0),
       COALESCE(contact_information,''), supervisor_id, is_active, created_at
FROM users WHERE id = ?`, id).Scan(
		&user.ID, &user.FullName, &user.Email, &hash, &user.Role, &user.Office,
		&user.Station, &user.SalaryPerAnnum, &user.ContactInformation,
		&supervisor, &active, &created)
	if err == sql.ErrNoRows {
		return User{}, "", ErrNotFound
	}
	if err != nil {
		return User{}, "", err
	}
	if supervisor.Valid {
		user.SupervisorID = &supervisor.String
	}
	user.IsActive = active == 1
	user.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return user, hash, nil
}

func (s *SQLite) UpdateProfile(id string, office, station, contact string) error {
	result, err := s.db.Exec(`
UPDATE users SET office=?, station=?, contact_information=? WHERE id=?`,
		office, station, contact, id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLite) ListUsers() ([]User, error) {
	rows, err := s.db.Query(`
SELECT id, full_name, email, role, COALESCE(office,''),
       COALESCE(station,''), COALESCE(salary_per_annum,0),
       COALESCE(contact_information,''), supervisor_id, is_active, created_at
FROM users ORDER BY full_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []User{}
	for rows.Next() {
		var u User
		var supervisor sql.NullString
		var active int
		var created string
		if err := rows.Scan(&u.ID, &u.FullName, &u.Email, &u.Role, &u.Office,
			&u.Station, &u.SalaryPerAnnum, &u.ContactInformation,
			&supervisor, &active, &created); err != nil {
			return nil, err
		}
		if supervisor.Valid {
			u.SupervisorID = &supervisor.String
		}
		u.IsActive = active == 1
		u.CreatedAt, _ = time.Parse(time.RFC3339, created)
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *SQLite) Audit(userID, action, entityType, entityID, changes string) error {
	_, err := s.db.Exec(`
INSERT INTO audit_logs (id,user_id,action,entity_type,entity_id,changes,created_at)
VALUES (?,?,?,?,?,?,?)`,
		randomID(), nullableString(userID), action, entityType, entityID, changes, time.Now().UTC().Format(time.RFC3339))
	return err
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullableString(v string) interface{} {
	if v == "" {
		return nil
	}
	return v
}

func randomID() string {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return time.Now().UTC().Format("20060102T150405.000000000")
	}
	return hex.EncodeToString(value)
}
