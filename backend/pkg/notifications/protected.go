package notifications

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

func bodyCipher(secret []byte) (cipher.AEAD, error) {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("amg-email-body-v1"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// ProtectBody encrypts sensitive queued content using a purpose-specific key.
// The event key is authenticated so ciphertext cannot be moved to another event.
func ProtectBody(message Message, secret []byte) (Message, error) {
	gcm, err := bodyCipher(secret)
	if err != nil {
		return Message{}, err
	}
	message.Body = base64.RawStdEncoding.EncodeToString(gcm.Seal(nil, nil, []byte(message.Body), []byte(message.Key)))
	message.EncryptedBody = true
	return message, nil
}

// ProtectedSender opens encrypted queued content immediately before delivery.
type ProtectedSender struct {
	Sender Sender
	Secret []byte
}

func (sender ProtectedSender) Send(ctx context.Context, message Message) error {
	if message.EncryptedBody {
		gcm, err := bodyCipher(sender.Secret)
		if err != nil {
			return err
		}
		encrypted, err := base64.RawStdEncoding.DecodeString(message.Body)
		if err != nil {
			return err
		}
		plain, err := gcm.Open(nil, nil, encrypted, []byte(message.Key))
		if err != nil {
			return err
		}
		message.Body = string(plain)
		message.EncryptedBody = false
	}
	return sender.Sender.Send(ctx, message)
}
