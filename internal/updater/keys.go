package updater

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// PublicKeyBase64 is the Ed25519 public key used to verify release checksums.txt.sig.
const PublicKeyBase64 = "k+ISAWOedqvx0xg7cJOzUKnP008KNY5QwSKRiu+1x+k="

func PublicKey() (ed25519.PublicKey, error) {
	return decodePublicKey(PublicKeyBase64)
}

func decodePublicKey(b64 string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, fmt.Errorf("decode public key: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid public key length: got %d, want %d", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

func VerifySignature(pub ed25519.PublicKey, message, sigEncoded []byte) error {
	if len(pub) != ed25519.PublicKeySize {
		return errors.New("некорректный публичный ключ проверки")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigEncoded)))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("некорректный формат подписи обновления")
	}
	if !ed25519.Verify(pub, message, sig) {
		return errors.New("не прошла проверка криптоподписи обновления")
	}
	return nil
}
