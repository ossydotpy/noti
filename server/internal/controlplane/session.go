package controlplane

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	AdminSessionAudience = "admin"
	AdminSessionIssuer   = "noti"
	AdminSessionType     = "admin_session"
	AdminSessionTTL      = 2 * time.Hour
)

var (
	ErrInvalidSession = errors.New("invalid admin session")
	ErrSessionExpired = errors.New("admin session expired")
)

type AdminSession struct {
	KeyID     pgtype.UUID
	Name      string
	Prefix    string
	Scope     string
	CSRFToken string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

type adminSessionClaims struct {
	jwt.RegisteredClaims
	Scope     string `json:"scope"`
	CSRFToken string `json:"csrf_token"`
	Name      string `json:"name"`
	Prefix    string `json:"prefix"`
	Type      string `json:"type"`
}

type SessionService struct {
	secret []byte
}

func NewSessionService(secret string) *SessionService {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("noti-admin-session"))
	return &SessionService{secret: mac.Sum(nil)}
}

func (s *SessionService) Issue(keyID pgtype.UUID, name string, prefix string, scope string) (AdminSession, string, error) {
	now := time.Now().UTC()
	csrfBytes := make([]byte, 32)
	if _, err := rand.Read(csrfBytes); err != nil {
		return AdminSession{}, "", fmt.Errorf("generate csrf token: %w", err)
	}
	jtiBytes := make([]byte, 16)
	if _, err := rand.Read(jtiBytes); err != nil {
		return AdminSession{}, "", fmt.Errorf("generate session jti: %w", err)
	}
	session := AdminSession{
		KeyID:     keyID,
		Name:      name,
		Prefix:    prefix,
		Scope:     scope,
		CSRFToken: base64.RawURLEncoding.EncodeToString(csrfBytes),
		IssuedAt:  now,
		ExpiresAt: now.Add(AdminSessionTTL),
	}
	claims := adminSessionClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   keyID.String(),
			Audience:  jwt.ClaimStrings{AdminSessionAudience},
			Issuer:    AdminSessionIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(session.ExpiresAt),
			ID:        hex.EncodeToString(jtiBytes),
		},
		Scope:     scope,
		CSRFToken: session.CSRFToken,
		Name:      name,
		Prefix:    prefix,
		Type:      AdminSessionType,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	compact, err := token.SignedString(s.secret)
	if err != nil {
		return AdminSession{}, "", fmt.Errorf("sign admin session: %w", err)
	}
	return session, compact, nil
}

func (s *SessionService) Verify(rawToken string) (AdminSession, error) {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithAudience(AdminSessionAudience),
		jwt.WithIssuer(AdminSessionIssuer),
		jwt.WithExpirationRequired(),
	)
	var claims adminSessionClaims
	parsed, err := parser.ParseWithClaims(rawToken, &claims, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method %v", token.Header["alg"])
		}
		return s.secret, nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return AdminSession{}, ErrSessionExpired
		}
		return AdminSession{}, ErrInvalidSession
	}
	if !parsed.Valid || claims.Type != AdminSessionType {
		return AdminSession{}, ErrInvalidSession
	}
	var keyID pgtype.UUID
	if err := keyID.Scan(claims.Subject); err != nil {
		return AdminSession{}, ErrInvalidSession
	}
	session := AdminSession{
		KeyID:     keyID,
		Name:      claims.Name,
		Prefix:    claims.Prefix,
		Scope:     claims.Scope,
		CSRFToken: claims.CSRFToken,
	}
	if claims.IssuedAt != nil {
		session.IssuedAt = claims.IssuedAt.Time
	}
	if claims.ExpiresAt != nil {
		session.ExpiresAt = claims.ExpiresAt.Time
	}
	if session.Scope != AdminScopeRead && session.Scope != AdminScopeSend && session.Scope != AdminScopeFull {
		return AdminSession{}, ErrInvalidSession
	}
	if session.CSRFToken == "" {
		return AdminSession{}, ErrInvalidSession
	}
	return session, nil
}
