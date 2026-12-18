package authimpl

import (
	"context"
	"encoding/hex"
	"fmt"

	"amg-ecommerce/backend/pkg/identity/auth"
	"amg-ecommerce/backend/pkg/notifications"
	"golang.org/x/crypto/bcrypt"
)

func (s *Service) RequestPasswordReset(ctx context.Context, email, origin string) error {
	email = normalize(email)
	if !validEmail(email) {
		return auth.ErrInvalidInput
	}
	token := newRefresh()
	hash := digest(token)
	message, err := notifications.ProtectBody(notifications.Message{
		Key:       "password-reset/" + hex.EncodeToString(hash),
		Recipient: email,
		Subject:   "Reset your AMG Co-op Market password",
		Body:      fmt.Sprintf("Use this link within 30 minutes to reset your password:\n%s/reset-password#token=%s\n\nIf you did not request a reset, you can ignore this email.\n", origin, token),
	}, s.signingKey)
	if err != nil {
		return err
	}
	return s.store.RequestPasswordReset(ctx, email, hash, message)
}

func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	if !validRefresh(token) || len(password) < 8 || len(password) > 72 {
		return auth.ErrInvalidInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.store.ResetPassword(ctx, digest(token), string(hash))
}
