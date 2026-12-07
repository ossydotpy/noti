package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

const Prefix = "ns_live_"

func Generate() (string, string, string, error) {
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return "", "", "", err
	}
	raw := Prefix + base64.RawURLEncoding.EncodeToString(rawBytes)
	return raw, Hash(raw), PrefixOf(raw), nil
}

func Hash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func PrefixOf(raw string) string {
	if len(raw) < 12 {
		return raw
	}
	return raw[:12]
}
