package store

import (
	"database/sql"
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("conflict")

type Role string

const (
	RoleOfficer    Role = "officer"
	RoleSupervisor Role = "supervisor"
	RoleAdmin      Role = "administrator"
)

type User struct {
	ID                   string    `json:"id"`
	FullName             string    `json:"fullName"`
	Email                string    `json:"email"`
	Role                 Role      `json:"role"`
	Office               string    `json:"office"`
	SocialSecurityNumber string    `json:"-"`
	Station              string    `json:"station"`
	SalaryPerAnnum       float64   `json:"salaryPerAnnum,omitempty"`
	ContactInformation   string    `json:"contactInformation"`
	SupervisorID         *string   `json:"supervisorId,omitempty"`
	IsActive             bool      `json:"isActive"`
	CreatedAt            time.Time `json:"createdAt"`
}

type TravelEntry struct {
	ID                 string    `json:"id"`
	UserID             string    `json:"-"`
	RequestID          string    `json:"-"`
	TripGroupID        *string   `json:"tripGroupId,omitempty"`
	SourceText         string    `json:"sourceText"`
	TravelDate         string    `json:"travelDate"`
	ReturnDate         string    `json:"returnDate,omitempty"`
	DepartureTime      string    `json:"departureTime"`
	ReturnTime         string    `json:"returnTime"`
	DepartureStation   string    `json:"departureStation"`
	Destination        string    `json:"destination"`
	Route              string    `json:"route"`
	NatureOfDuties     string    `json:"natureOfDuties"`
	Transportation     string    `json:"transportation"`
	MilesTravelled     *float64  `json:"milesTravelled,omitempty"`
	DurationMinutes    *int      `json:"durationMinutes,omitempty"`
	Status             string    `json:"status"`
	MissingFields      []string  `json:"missingFields"`
	PotentialDuplicate bool      `json:"potentialDuplicate,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

type TripGroup struct {
	ID          string    `json:"id"`
	UserID      string    `json:"-"`
	Description string    `json:"description"`
	StartDate   string    `json:"startDate,omitempty"`
	EndDate     string    `json:"endDate,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Repository interface {
	UserCount() (int, error)
	CreateUser(user User, passwordHash string) error
	FindUserByEmail(email string) (User, string, error)
	FindUserByID(id string) (User, error)
	UpdateProfile(id string, office, station, contact string) error
	ListUsers() ([]User, error)
	Audit(userID, action, entityType, entityID, changes string) error
	CreateTravelEntry(entry TravelEntry) (TravelEntry, error)
	ListTravelEntries(userID string) ([]TravelEntry, error)
	FindTravelEntry(userID, entryID string) (TravelEntry, error)
	UpdateTravelEntry(entry TravelEntry) error
	HasPotentialDuplicate(entry TravelEntry) (bool, error)
	CreateTripGroup(group TripGroup) (TripGroup, error)
	ListTripGroups(userID string) ([]TripGroup, error)
	FindTripGroup(userID, groupID string) (TripGroup, error)
}

type SQLite struct {
	db *sql.DB
}

func NewSQLite(db *sql.DB) (*SQLite, error) {
	s := &SQLite{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}
