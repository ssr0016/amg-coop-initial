package rest

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"amg-ecommerce/backend/pkg/identity/accesscontrol"
	"amg-ecommerce/backend/pkg/identity/auth"
	"amg-ecommerce/backend/pkg/identity/auth/authimpl"
	"amg-ecommerce/backend/pkg/identity/user"
)

const sessionCookie = "amg_session"

type Server struct {
	auth            *authimpl.Service
	origin          string
	secure          bool
	recoveryEnabled bool
	loginMu         sync.Mutex
	loginAttempts   map[string]int
	loginWindow     time.Time
}

func NewServer(service *authimpl.Service, origin string) *Server {
	return &Server{auth: service, origin: origin, secure: strings.HasPrefix(origin, "https://"), loginAttempts: make(map[string]int)}
}

func (s *Server) Origin() string { return s.origin }

func (s *Server) EnableRecovery() { s.recoveryEnabled = true }

func (s *Server) Mount(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/password-reset/request", s.requestPasswordReset)
	mux.HandleFunc("POST /api/auth/password-reset/confirm", s.resetPassword)
	mux.HandleFunc("POST /api/auth/refresh", s.refresh)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/auth/me", s.me)
	mux.HandleFunc("PUT /api/users/{id}/role", s.requireBearer(accesscontrol.AssignRole, s.assignRole))
	mux.HandleFunc("GET /api/admin/members", s.Require(accesscontrol.ReviewMembers, s.members))
	mux.HandleFunc("PATCH /api/admin/members/{id}", s.Require(accesscontrol.ReviewMembers, s.review))
}

func (s *Server) ProtectOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if origin := r.Header.Get("Origin"); mutating(r.Method) && origin != "" && origin != s.origin {
			problem(w, http.StatusForbidden, "Request origin is not allowed.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func mutating(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func (s *Server) checkOrigin(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Origin") == s.origin {
		return true
	}
	problem(w, http.StatusForbidden, "Request origin is not allowed.")
	return false
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		auth.Application
		Username *string `json:"username"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Username != nil || len(r.Header["Authorization"]) > 0 {
		s.requireBearer(accesscontrol.CreateUser, func(w http.ResponseWriter, r *http.Request, _ user.User) {
			if input.Username == nil || input.Name != "" || input.MemberID != "" || input.Contact != "" {
				problem(w, http.StatusBadRequest, "Enter username, email, and password.")
				return
			}
			if err := s.auth.Register(r.Context(), *input.Username, input.Email, input.Password); err != nil {
				respondError(w, err)
				return
			}
			w.WriteHeader(http.StatusCreated)
		})(w, r)
		return
	}
	if !s.checkOrigin(w, r) {
		return
	}
	err := s.auth.Apply(r.Context(), input.Application)
	switch {
	case errors.Is(err, auth.ErrInvalidInput):
		problem(w, http.StatusBadRequest, "Enter valid member details and a password of 8 to 72 bytes.")
	case errors.Is(err, auth.ErrConflict):
		problem(w, http.StatusConflict, "That email or member ID is already registered.")
	case err != nil:
		respondError(w, err)
	default:
		respond(w, http.StatusCreated, map[string]string{"status": user.Pending, "message": auth.ErrPending.Error()})
	}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Login    *string `json:"login"`
		Email    *string `json:"email"`
		Password string  `json:"password"`
	}
	if !decode(w, r, &input) {
		return
	}
	if (input.Login == nil) == (input.Email == nil) {
		problem(w, http.StatusBadRequest, "Provide either login or email.")
		return
	}
	if input.Email != nil && !s.checkOrigin(w, r) {
		return
	}
	if !s.allowAuthAttempt(r.RemoteAddr, "login") {
		w.Header().Set("Retry-After", "60")
		problem(w, http.StatusTooManyRequests, "too many login attempts")
		return
	}
	if input.Login != nil {
		tokens, err := s.auth.Login(r.Context(), *input.Login, input.Password)
		if err != nil {
			respondError(w, err)
			return
		}
		respond(w, http.StatusOK, tokens)
		return
	}
	account, token, err := s.auth.LoginSession(r.Context(), *input.Email, input.Password, cookieValue(r))
	if errors.Is(err, auth.ErrUnauthorized) {
		problem(w, http.StatusUnauthorized, "Email or password is incorrect.")
		return
	}
	if err != nil {
		respondError(w, err)
		return
	}
	s.setCookie(w, token, int(authimpl.SessionLifetime.Seconds()))
	respond(w, http.StatusOK, account)
}

func (s *Server) allowAuthAttempt(address, purpose string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	now := time.Now()
	if !now.Before(s.loginWindow) {
		clear(s.loginAttempts)
		s.loginWindow = now.Add(time.Minute)
	}
	key := purpose + "/" + host
	attempts, exists := s.loginAttempts[key]
	if attempts >= 10 || (!exists && len(s.loginAttempts) >= 1024) {
		return false
	}
	s.loginAttempts[key]++
	return true
}

type refreshCommand struct {
	RefreshToken string `json:"refresh_token"`
}

func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	var input refreshCommand
	if !decode(w, r, &input) {
		return
	}
	tokens, err := s.auth.Refresh(r.Context(), input.RefreshToken)
	if err != nil {
		respondError(w, err)
		return
	}
	respond(w, http.StatusOK, tokens)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	var input refreshCommand
	decoder := requestDecoder(w, r)
	switch err := decoder.Decode(&input); {
	case err == io.EOF:
		if !s.checkOrigin(w, r) {
			return
		}
		if token := cookieValue(r); token != "" {
			if err := s.auth.LogoutSession(r.Context(), token); err != nil {
				respondError(w, err)
				return
			}
		}
		s.setCookie(w, "", -1)
	case err != nil || decoder.Decode(new(any)) != io.EOF:
		problem(w, http.StatusBadRequest, "Enter valid request details.")
		return
	default:
		if err := s.auth.Logout(r.Context(), input.RefreshToken); err != nil {
			respondError(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func cookieValue(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (s *Server) setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/api", MaxAge: maxAge, HttpOnly: true,
		Secure: s.secure, SameSite: http.SameSiteLaxMode})
}

func (s *Server) current(w http.ResponseWriter, r *http.Request, bearer bool) (user.User, bool) {
	if bearer {
		values := r.Header["Authorization"]
		if len(values) != 1 {
			respondError(w, auth.ErrUnauthorized)
			return user.User{}, false
		}
		parts := strings.Fields(values[0])
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			respondError(w, auth.ErrUnauthorized)
			return user.User{}, false
		}
		account, err := s.auth.Authenticate(r.Context(), parts[1])
		if err != nil {
			respondError(w, err)
		}
		return account, err == nil
	}
	token := cookieValue(r)
	if token == "" {
		problem(w, http.StatusUnauthorized, "Sign in to continue.")
		return user.User{}, false
	}
	if mutating(r.Method) && !s.checkOrigin(w, r) {
		return user.User{}, false
	}
	account, err := s.auth.Session(r.Context(), token)
	if errors.Is(err, auth.ErrUnauthorized) {
		problem(w, http.StatusUnauthorized, "Sign in to continue.")
	} else if err != nil {
		respondError(w, err)
	}
	return account, err == nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	bearer := len(r.Header["Authorization"]) > 0
	account, ok := s.current(w, r, bearer)
	if !ok {
		return
	}
	if bearer {
		respond(w, http.StatusOK, auth.Principal{UserID: account.ID, Role: accesscontrol.APIRole(account.Role)})
		return
	}
	respond(w, http.StatusOK, account)
}

type accountHandler func(http.ResponseWriter, *http.Request, user.User)

func (s *Server) Require(action string, next accountHandler) http.HandlerFunc {
	return s.require(action, false, next)
}

func (s *Server) requireBearer(action string, next accountHandler) http.HandlerFunc {
	return s.require(action, true, next)
}

func (s *Server) require(action string, bearerOnly bool, next accountHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		bearer := bearerOnly || len(r.Header["Authorization"]) > 0
		account, ok := s.current(w, r, bearer)
		if !ok {
			return
		}
		if !accesscontrol.Allows(account.Role, action) {
			message := auth.ErrForbidden.Error()
			if !bearer {
				message = "Administrator access is required."
				if action == accesscontrol.Shop {
					message = "Member access is required."
				}
			}
			problem(w, http.StatusForbidden, message)
			return
		}
		next(w, r, account)
	}
}

func (s *Server) assignRole(w http.ResponseWriter, r *http.Request, actor user.User) {
	var input struct {
		Role string `json:"role"`
	}
	if !decode(w, r, &input) {
		return
	}
	if err := s.auth.AssignRole(r.Context(), actor.ID, r.PathValue("id"), input.Role); err != nil {
		respondError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) members(w http.ResponseWriter, r *http.Request, _ user.User) {
	accounts, err := s.auth.Members(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	respond(w, http.StatusOK, accounts)
}

func (s *Server) review(w http.ResponseWriter, r *http.Request, _ user.User) {
	var input struct {
		Status string `json:"status"`
	}
	if !decode(w, r, &input) {
		return
	}
	account, err := s.auth.Review(r.Context(), r.PathValue("id"), input.Status)
	if errors.Is(err, auth.ErrInvalidInput) {
		problem(w, http.StatusBadRequest, "Choose approved or rejected.")
		return
	}
	if err != nil {
		respondError(w, err)
		return
	}
	respond(w, http.StatusOK, account)
}

func requestDecoder(w http.ResponseWriter, r *http.Request) *json.Decoder {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	return decoder
}

func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	decoder := requestDecoder(w, r)
	if err := decoder.Decode(value); err != nil || decoder.Decode(new(any)) != io.EOF {
		problem(w, http.StatusBadRequest, "Enter valid request details.")
		return false
	}
	return true
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func problem(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}

func respondError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrUnauthorized):
		problem(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, auth.ErrInvalidInput):
		problem(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, auth.ErrPending), errors.Is(err, auth.ErrRejected), errors.Is(err, auth.ErrForbidden):
		problem(w, http.StatusForbidden, err.Error())
	case errors.Is(err, auth.ErrConflict), errors.Is(err, auth.ErrReviewed), errors.Is(err, auth.ErrRoleConflict):
		problem(w, http.StatusConflict, err.Error())
	case errors.Is(err, auth.ErrNotFound):
		problem(w, http.StatusNotFound, err.Error())
	default:
		log.Printf("identity request failed: %T", err)
		problem(w, http.StatusInternalServerError, "The market is temporarily unavailable.")
	}
}
