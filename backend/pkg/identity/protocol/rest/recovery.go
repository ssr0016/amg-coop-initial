package rest

import (
	"amg-ecommerce/backend/pkg/identity/auth"
	"errors"
	"net/http"
)

func (s *Server) requestPasswordReset(w http.ResponseWriter, r *http.Request) {
	if !s.recoveryEnabled {
		problem(w, http.StatusServiceUnavailable, "Password recovery is temporarily unavailable. Contact the cooperative admin.")
		return
	}
	var input struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &input) || !s.checkOrigin(w, r) {
		return
	}
	if !s.allowAuthAttempt(r.RemoteAddr, "recovery-request") {
		w.Header().Set("Retry-After", "60")
		problem(w, http.StatusTooManyRequests, "Too many recovery attempts. Try again in a minute.")
		return
	}
	if err := s.auth.RequestPasswordReset(r.Context(), input.Email, s.origin); err != nil {
		respondError(w, err)
		return
	}
	respond(w, http.StatusAccepted, map[string]string{"message": "If an approved account exists, a password reset email will be sent."})
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decode(w, r, &input) || !s.checkOrigin(w, r) {
		return
	}
	if !s.allowAuthAttempt(r.RemoteAddr, "recovery-reset") {
		w.Header().Set("Retry-After", "60")
		problem(w, http.StatusTooManyRequests, "Too many recovery attempts. Try again in a minute.")
		return
	}
	err := s.auth.ResetPassword(r.Context(), input.Token, input.Password)
	if errors.Is(err, auth.ErrInvalidInput) {
		problem(w, http.StatusBadRequest, "The reset link is invalid or expired, or the password is not 8 to 72 bytes.")
		return
	}
	if err != nil {
		respondError(w, err)
		return
	}
	s.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}
