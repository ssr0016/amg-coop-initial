package authimpl

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"golang.org/x/crypto/bcrypt"

	"amg-ecommerce/backend/pkg/identity/accesscontrol"
	"amg-ecommerce/backend/pkg/identity/auth"
	"amg-ecommerce/backend/pkg/identity/user"
)

const (
	issuer          = "amg-market"
	audience        = "amg-market-api"
	SessionLifetime = 12 * time.Hour
	accessLifetime  = 5 * time.Minute
	refreshLifetime = 7 * 24 * time.Hour
)

var (
	validContact  = regexp.MustCompile(`^[+\d][\d\s()-]{6,19}$`)
	validUsername = regexp.MustCompile(`^[a-z0-9._-]{1,64}$`)
	validID       = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
)

type Service struct {
	store      auth.Store
	signingKey []byte
	dummyHash  []byte
}

type claims struct {
	Role     string `json:"role"`
	FamilyID int64  `json:"sid"`
	jwt.RegisteredClaims
}

func NewService(store auth.Store, signingKey string) (*Service, error) {
	if len(signingKey) < 32 {
		return nil, errors.New("JWT_SIGNING_KEY must contain at least 32 bytes")
	}
	dummyHash, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Service{store: store, signingKey: []byte(signingKey), dummyHash: dummyHash}, nil
}

func (s *Service) Apply(ctx context.Context, input auth.Application) error {
	name := strings.TrimSpace(input.Name)
	email := normalize(input.Email)
	memberID := strings.ToUpper(strings.TrimSpace(input.MemberID))
	contact := strings.TrimSpace(input.Contact)
	if name == "" || len(name) > 100 || !validEmail(email) || memberID == "" || len(memberID) > 40 || !validContact.MatchString(contact) {
		return auth.ErrInvalidInput
	}
	return s.create(ctx, user.User{Name: name, Email: email, MemberID: memberID, Contact: contact, Role: "member", Status: user.Pending}, "", input.Password, false)
}

func (s *Service) Register(ctx context.Context, username, email, password string) error {
	username, email = normalize(username), normalize(email)
	if !validUsername.MatchString(username) || !validEmail(email) {
		return auth.ErrInvalidInput
	}
	return s.create(ctx, user.User{Name: username, Email: email, Role: "member", Status: user.Approved}, username, password, false)
}

func (s *Service) SeedAdmin(ctx context.Context, email, password string) error {
	email = normalize(email)
	if !validEmail(email) || len(password) < 12 || len(password) > 72 {
		return errors.New("set a valid ADMIN_EMAIL and ADMIN_PASSWORD of 12 to 72 bytes")
	}
	return s.create(ctx, user.User{Name: "Co-op Admin", Email: email, Role: "admin", Status: user.Approved}, "", password, true)
}

func (s *Service) create(ctx context.Context, account user.User, username, password string, seed bool) error {
	if len(password) < 8 || len(password) > 72 {
		return auth.ErrInvalidInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.store.Create(ctx, account, username, string(hash), seed)
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func validEmail(email string) bool {
	address, err := mail.ParseAddress(email)
	_, domain, found := strings.Cut(email, "@")
	return len(email) <= 150 && err == nil && address.Address == email && found && strings.Contains(domain, ".")
}

func (s *Service) credentials(ctx context.Context, login, password string) (user.User, error) {
	account, hash, err := s.store.FindByLogin(ctx, normalize(login))
	if err != nil && !errors.Is(err, auth.ErrNotFound) {
		return user.User{}, err
	}
	verifier := s.dummyHash
	if err == nil {
		verifier = []byte(hash)
	}
	if len(password) > 72 || bcrypt.CompareHashAndPassword(verifier, []byte(password)) != nil || err != nil {
		return user.User{}, auth.ErrUnauthorized
	}
	switch account.Status {
	case user.Approved:
		return account, nil
	case user.Rejected:
		return user.User{}, auth.ErrRejected
	default:
		return user.User{}, auth.ErrPending
	}
}

func (s *Service) LoginSession(ctx context.Context, email, password, prior string) (user.User, string, error) {
	if !strings.Contains(email, "@") {
		return user.User{}, "", auth.ErrUnauthorized
	}
	account, err := s.credentials(ctx, email, password)
	if err != nil {
		return user.User{}, "", err
	}
	token := rand.Text()
	err = s.store.SaveSession(ctx, account, digest(token), digest(prior), time.Now().Add(SessionLifetime))
	return account, token, err
}

func (s *Service) Session(ctx context.Context, token string) (user.User, error) {
	return s.store.FindSession(ctx, digest(token))
}

func (s *Service) LogoutSession(ctx context.Context, token string) error {
	return s.store.RevokeSession(ctx, digest(token))
}

func (s *Service) Login(ctx context.Context, login, password string) (auth.Tokens, error) {
	account, err := s.credentials(ctx, login, password)
	if err != nil {
		return auth.Tokens{}, err
	}
	refresh := newRefresh()
	family, err := s.store.SaveRefresh(ctx, account, digest(refresh), time.Now().Add(refreshLifetime))
	if err != nil {
		return auth.Tokens{}, err
	}
	return s.issue(account, family, refresh)
}

func (s *Service) Refresh(ctx context.Context, token string) (auth.Tokens, error) {
	if !validRefresh(token) {
		return auth.Tokens{}, auth.ErrUnauthorized
	}
	refresh := newRefresh()
	account, family, err := s.store.RotateRefresh(ctx, digest(token), digest(refresh))
	if err != nil {
		return auth.Tokens{}, err
	}
	return s.issue(account, family, refresh)
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if !validRefresh(token) {
		return auth.ErrUnauthorized
	}
	return s.store.RevokeRefresh(ctx, digest(token))
}

func (s *Service) Authenticate(ctx context.Context, raw string) (user.User, error) {
	value, err := s.validate(raw)
	if err != nil {
		return user.User{}, err
	}
	account, err := s.store.FindRefreshFamily(ctx, value.Subject, value.FamilyID)
	if err != nil {
		return user.User{}, err
	}
	if accesscontrol.APIRole(account.Role) != value.Role {
		return user.User{}, auth.ErrUnauthorized
	}
	return account, nil
}

func (s *Service) validate(raw string) (claims, error) {
	var value claims
	token, err := jwt.ParseWithClaims(raw, &value, func(_ *jwt.Token) (any, error) {
		return s.signingKey, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !token.Valid || value.ExpiresAt == nil || value.FamilyID < 1 ||
		!value.VerifyIssuer(issuer, true) || !value.VerifyAudience(audience, true) ||
		!validID.MatchString(value.Subject) || accesscontrol.StoredRole(value.Role) == "" {
		return claims{}, auth.ErrUnauthorized
	}
	return value, nil
}

func (s *Service) issue(account user.User, family int64, refresh string) (auth.Tokens, error) {
	now := time.Now()
	value := claims{Role: accesscontrol.APIRole(account.Role), FamilyID: family, RegisteredClaims: jwt.RegisteredClaims{
		Issuer: issuer, Audience: jwt.ClaimStrings{audience}, Subject: account.ID,
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(accessLifetime)),
	}}
	access, err := jwt.NewWithClaims(jwt.SigningMethodHS256, value).SignedString(s.signingKey)
	return auth.Tokens{AccessToken: access, RefreshToken: refresh}, err
}

func newRefresh() string {
	var raw [32]byte
	rand.Read(raw[:])
	return base64.RawURLEncoding.EncodeToString(raw[:])
}

func validRefresh(token string) bool {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil && len(raw) == 32
}

func digest(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func (s *Service) Members(ctx context.Context) ([]user.User, error) {
	return s.store.Members(ctx)
}

func (s *Service) Review(ctx context.Context, id, status string) (user.User, error) {
	if status != user.Approved && status != user.Rejected {
		return user.User{}, auth.ErrInvalidInput
	}
	return s.store.Review(ctx, id, status)
}

func (s *Service) AssignRole(ctx context.Context, actorID, id, role string) error {
	id = strings.ToLower(id)
	storedRole := accesscontrol.StoredRole(role)
	if !validID.MatchString(id) || storedRole == "" {
		return auth.ErrInvalidInput
	}
	return s.store.AssignRole(ctx, actorID, id, storedRole)
}
