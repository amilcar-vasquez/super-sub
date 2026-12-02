package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"supersub/internal/auth"
	"supersub/internal/store"
)

type Server struct {
	repo     store.Repository
	sessions *auth.Sessions
	mux      *http.ServeMux
}

func New(repo store.Repository, sessions *auth.Sessions) *Server {
	s := &Server{repo: repo, sessions: sessions, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("POST /api/auth/bootstrap", s.bootstrap)
	s.mux.HandleFunc("POST /api/auth/login", s.login)
	s.mux.HandleFunc("POST /api/auth/logout", s.logout)
	s.mux.HandleFunc("GET /api/auth/me", s.requireSession(s.me))
	s.mux.HandleFunc("GET /api/me/profile", s.requireSession(s.getProfile))
	s.mux.HandleFunc("PUT /api/me/profile", s.requireSession(s.putProfile))
	s.mux.HandleFunc("GET /api/users", s.requireRole(store.RoleAdmin, s.listUsers))
	s.mux.HandleFunc("POST /api/users", s.requireRole(store.RoleAdmin, s.createUser))
	s.mux.HandleFunc("GET /api/travel/entries", s.requireSession(s.listTravelEntries))
	s.mux.HandleFunc("POST /api/travel/entries", s.requireSession(s.createTravelEntry))
	s.mux.HandleFunc("PATCH /api/travel/entries/{id}", s.requireSession(s.updateTravelEntry))
	s.mux.HandleFunc("POST /api/travel/entries/{id}/confirm", s.requireSession(s.confirmTravelEntry))
	s.mux.HandleFunc("GET /api/travel/groups", s.requireSession(s.listTripGroups))
	s.mux.HandleFunc("POST /api/travel/groups", s.requireSession(s.createTripGroup))
}

type envelope map[string]interface{}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, envelope{"status": "ok", "service": "supersub-api"})
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	count, err := s.repo.UserCount()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "database error"})
		return
	}
	if count != 0 {
		writeJSON(w, http.StatusConflict, envelope{"error": "bootstrap is only allowed once"})
		return
	}

	var input struct {
		FullName string `json:"fullName"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Office   string `json:"office"`
		Station  string `json:"station"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "invalid JSON"})
		return
	}
	if strings.TrimSpace(input.FullName) == "" || !validEmail(input.Email) ||
		len(input.Password) < 12 {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "full name, valid email and a 12-character password are required"})
		return
	}
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "password error"})
		return
	}
	user := store.User{
		ID: randomID(), FullName: strings.TrimSpace(input.FullName),
		Email: strings.TrimSpace(input.Email), Role: store.RoleAdmin,
		Office: strings.TrimSpace(input.Office), Station: strings.TrimSpace(input.Station),
		IsActive: true,
	}
	if err := s.repo.CreateUser(user, hash); err != nil {
		writeJSON(w, http.StatusConflict, envelope{"error": "could not create account"})
		return
	}
	_ = s.repo.Audit(user.ID, "bootstrap", "user", user.ID, "{}")
	s.loginUser(w, user)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "invalid JSON"})
		return
	}
	user, hash, err := s.repo.FindUserByEmail(input.Email)
	if err != nil || !user.IsActive || !auth.CheckPassword(input.Password, hash) {
		time.Sleep(100 * time.Millisecond)
		writeJSON(w, http.StatusUnauthorized, envelope{"error": "invalid email or password"})
		return
	}
	s.loginUser(w, user)
}

func (s *Server) loginUser(w http.ResponseWriter, user store.User) {
	token, err := s.sessions.Create(user.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "session error"})
		return
	}
	http.SetCookie(w, auth.SessionCookie(token))
	writeJSON(w, http.StatusOK, envelope{"user": user})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("session"); err == nil {
		s.sessions.Delete(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	writeJSON(w, http.StatusOK, envelope{"ok": true})
}

func (s *Server) requireSession(next func(http.ResponseWriter, *http.Request, store.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, envelope{"error": "authentication required"})
			return
		}
		id, err := s.sessions.Verify(cookie.Value)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, envelope{"error": "authentication required"})
			return
		}
		user, err := s.repo.FindUserByID(id)
		if err != nil || !user.IsActive {
			writeJSON(w, http.StatusUnauthorized, envelope{"error": "authentication required"})
			return
		}
		next(w, r, user)
	}
}

func (s *Server) requireRole(role store.Role, next func(http.ResponseWriter, *http.Request, store.User)) http.HandlerFunc {
	return s.requireSession(func(w http.ResponseWriter, r *http.Request, user store.User) {
		if user.Role != role {
			writeJSON(w, http.StatusForbidden, envelope{"error": "insufficient permissions"})
			return
		}
		next(w, r, user)
	})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, user store.User) {
	writeJSON(w, http.StatusOK, envelope{"user": user})
}

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request, user store.User) {
	writeJSON(w, http.StatusOK, envelope{"profile": user})
}

func (s *Server) putProfile(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Office             string `json:"office"`
		Station            string `json:"station"`
		ContactInformation string `json:"contactInformation"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "invalid JSON"})
		return
	}
	if err := s.repo.UpdateProfile(user.ID, strings.TrimSpace(input.Office),
		strings.TrimSpace(input.Station), strings.TrimSpace(input.ContactInformation)); err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "profile update failed"})
		return
	}
	_ = s.repo.Audit(user.ID, "update_profile", "user", user.ID, "{}")
	updated, _ := s.repo.FindUserByID(user.ID)
	writeJSON(w, http.StatusOK, envelope{"profile": updated})
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, user store.User) {
	users, err := s.repo.ListUsers()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "database error"})
		return
	}
	writeJSON(w, http.StatusOK, envelope{"users": users})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, admin store.User) {
	var input struct {
		FullName             string     `json:"fullName"`
		Email                string     `json:"email"`
		Password             string     `json:"password"`
		Role                 store.Role `json:"role"`
		Office               string     `json:"office"`
		Station              string     `json:"station"`
		ContactInformation   string     `json:"contactInformation"`
		SocialSecurityNumber string     `json:"socialSecurityNumber"`
		SupervisorID         *string    `json:"supervisorId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "invalid JSON"})
		return
	}
	input.FullName = strings.TrimSpace(input.FullName)
	input.Email = strings.TrimSpace(input.Email)
	if input.FullName == "" {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "full name is required"})
		return
	}
	if input.Role != store.RoleOfficer && input.Role != store.RoleSupervisor && input.Role != store.RoleAdmin {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "invalid role"})
		return
	}
	if len(input.Password) < 12 || !validEmail(input.Email) {
		writeJSON(w, http.StatusBadRequest, envelope{"error": "valid email and a 12-character password are required"})
		return
	}
	if input.SupervisorID != nil {
		*input.SupervisorID = strings.TrimSpace(*input.SupervisorID)
		if *input.SupervisorID == "" {
			input.SupervisorID = nil
		} else if input.Role != store.RoleOfficer {
			writeJSON(w, http.StatusBadRequest, envelope{"error": "only officers can be assigned a supervisor"})
			return
		} else {
			supervisor, err := s.repo.FindUserByID(*input.SupervisorID)
			if err != nil || !supervisor.IsActive || supervisor.Role != store.RoleSupervisor {
				writeJSON(w, http.StatusBadRequest, envelope{"error": "assigned supervisor must be an active supervisor account"})
				return
			}
		}
	}
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "password error"})
		return
	}
	user := store.User{
		ID: randomID(), FullName: strings.TrimSpace(input.FullName),
		Email: strings.TrimSpace(input.Email), Role: input.Role,
		Office: strings.TrimSpace(input.Office), Station: strings.TrimSpace(input.Station),
		ContactInformation:   strings.TrimSpace(input.ContactInformation),
		SocialSecurityNumber: input.SocialSecurityNumber,
		SupervisorID:         input.SupervisorID, IsActive: true,
	}
	if err := s.repo.CreateUser(user, hash); err != nil {
		if err == store.ErrConflict {
			writeJSON(w, http.StatusConflict, envelope{"error": "an account with this email already exists"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, envelope{"error": "could not create account"})
		return
	}
	_ = s.repo.Audit(admin.ID, "create_user", "user", user.ID, "{}")
	writeJSON(w, http.StatusCreated, envelope{"user": user})
}

func validEmail(email string) bool {
	email = strings.TrimSpace(email)
	return strings.Contains(email, "@") && strings.Contains(email, ".")
}

func randomID() string {
	return time.Now().UTC().Format("20060102T150405.000000000")
}
