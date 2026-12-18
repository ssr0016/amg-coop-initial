package auth

import (
	"context"
	"errors"
	"time"

	"amg-ecommerce/backend/pkg/identity/user"
	"amg-ecommerce/backend/pkg/notifications"
)

var (
	ErrUnauthorized = errors.New("invalid credentials or token")
	ErrInvalidInput = errors.New("invalid input")
	ErrConflict     = errors.New("user already exists")
	ErrNotFound     = errors.New("user not found")
	ErrPending      = errors.New("Your account is awaiting admin approval.")
	ErrRejected     = errors.New("Your application was declined. Contact the cooperative admin.")
	ErrForbidden    = errors.New("permission denied")
	ErrReviewed     = errors.New("This member application is no longer pending.")
	ErrRoleConflict = errors.New("only approved accounts other than bootstrapped administrators can change roles")
)

type Store interface {
	Create(context.Context, user.User, string, string, bool) error
	FindByLogin(context.Context, string) (user.User, string, error)
	RequestPasswordReset(context.Context, string, []byte, notifications.Message) error
	ResetPassword(context.Context, []byte, string) error
	Members(context.Context) ([]user.User, error)
	Review(context.Context, string, string) (user.User, error)
	AssignRole(context.Context, string, string, string) error
	SaveSession(context.Context, user.User, []byte, []byte, time.Time) error
	FindSession(context.Context, []byte) (user.User, error)
	RevokeSession(context.Context, []byte) error
	SaveRefresh(context.Context, user.User, []byte, time.Time) (int64, error)
	RotateRefresh(context.Context, []byte, []byte) (user.User, int64, error)
	FindRefreshFamily(context.Context, string, int64) (user.User, error)
	RevokeRefresh(context.Context, []byte) error
}

type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type Principal struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
}

type Application struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	MemberID string `json:"memberId"`
	Contact  string `json:"contact"`
}
