package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

const LivePrefix = "ns_live_"
const AdminPrefix = "ns_admin_"

var knownPrefixes = []string{LivePrefix, AdminPrefix}

func Generate() (string, string, string, error) {
	return GenerateForPrefix(LivePrefix)
}

func GenerateForPrefix(prefix string) (string, string, string, error) {
	known := false
	for _, candidate := range knownPrefixes {
		if prefix == candidate {
			known = true
			break
		}
	}
	if !known {
		return "", "", "", fmt.Errorf("unknown key prefix %q", prefix)
	}
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return "", "", "", err
	}
	raw := prefix + base64.RawURLEncoding.EncodeToString(rawBytes)
	return raw, Hash(raw), PrefixOf(raw), nil
}

func Hash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func PrefixOf(raw string) string {
	for _, prefix := range knownPrefixes {
		if strings.HasPrefix(raw, prefix) {
			length := len(prefix) + 4
			if len(raw) < length {
				return raw
			}
			return raw[:length]
		}
	}
	if len(raw) < 12 {
		return raw
	}
	return raw[:12]
}
