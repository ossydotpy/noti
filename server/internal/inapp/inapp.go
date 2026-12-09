package inapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/store"
)

const (
	SATPrefix            = "ns_sat_"
	SRTPrefix            = "ns_srt_"
	DefaultAccessExpiry  = 900
	MaxAccessExpiry      = 3600
	DefaultRefreshExpiry = 2592000
	MaxRefreshExpiry     = 7776000
	Issuer               = "noti"
	Audience             = "in_app"
	TokenTypeSAT         = "sat"
	ScopeInApp           = "in_app"
)

var (
	ErrInvalidToken        = errors.New("invalid token")
	ErrTokenExpired        = errors.New("token expired")
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
)

type Claims struct {
	SubscriberID pgtype.UUID
	ProjectID    pgtype.UUID
	ExternalID   string
	Audience     string
	Issuer       string
	Scope        []string
	Type         string
	IssuedAt     time.Time
	ExpiresAt    time.Time
}

type satClaims struct {
	jwt.RegisteredClaims
	ExtID string   `json:"ext_id"`
	Pid   string   `json:"pid"`
	Scope []string `json:"scope"`
	Type  string   `json:"type"`
}

type Service struct {
	queries *store.Queries
	secret  []byte
}

func NewService(queries *store.Queries, secret string) *Service {
	return &Service{queries: queries, secret: []byte(secret)}
}

func effectiveExpiry(requested *int, fallback int, maximum int) int {
	if requested == nil || *requested <= 0 {
		return fallback
	}
	if *requested > maximum {
		return maximum
	}
	return *requested
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func metadataOrEmpty(metadata []byte) []byte {
	if len(metadata) == 0 {
		return []byte("{}")
	}
	return metadata
}

func (s *Service) issuePair(ctx context.Context, subscriber store.Subscriber, projectID pgtype.UUID, effectiveSAT int, effectiveSRT int, metadata []byte) (string, string, int, error) {
	now := time.Now().UTC()
	randomBytes := make([]byte, 32)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", "", 0, fmt.Errorf("generate refresh token randomness: %w", err)
	}
	rawSRT := SRTPrefix + base64.RawURLEncoding.EncodeToString(randomBytes)
	if _, err := s.queries.CreateSubscriberRefreshToken(ctx, store.CreateSubscriberRefreshTokenParams{
		ProjectID:    projectID,
		SubscriberID: subscriber.ID,
		TokenHash:    hashToken(rawSRT),
		ExpiresAt:    pgtype.Timestamptz{Time: now.Add(time.Duration(effectiveSRT) * time.Second), Valid: true},
		Metadata:     metadataOrEmpty(metadata),
	}); err != nil {
		return "", "", 0, fmt.Errorf("store refresh token: %w", err)
	}
	jtiBytes := make([]byte, 16)
	if _, err := rand.Read(jtiBytes); err != nil {
		return "", "", 0, fmt.Errorf("generate access token jti: %w", err)
	}
	claims := jwt.MapClaims{
		"sub":    subscriber.ID.String(),
		"aud":    Audience,
		"iss":    Issuer,
		"iat":    now.Unix(),
		"exp":    now.Add(time.Duration(effectiveSAT) * time.Second).Unix(),
		"jti":    hex.EncodeToString(jtiBytes),
		"ext_id": subscriber.ExternalID,
		"pid":    projectID.String(),
		"scope":  []string{ScopeInApp},
		"type":   TokenTypeSAT,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	compact, err := token.SignedString(s.secret)
	if err != nil {
		return "", "", 0, fmt.Errorf("sign access token: %w", err)
	}
	return SATPrefix + compact, rawSRT, effectiveSAT, nil
}

func (s *Service) Issue(ctx context.Context, subscriber store.Subscriber, projectID pgtype.UUID, requestedSAT *int, requestedSRT *int, metadata []byte) (string, string, int, error) {
	return s.issuePair(
		ctx,
		subscriber,
		projectID,
		effectiveExpiry(requestedSAT, DefaultAccessExpiry, MaxAccessExpiry),
		effectiveExpiry(requestedSRT, DefaultRefreshExpiry, MaxRefreshExpiry),
		metadata,
	)
}

func (s *Service) Rotate(ctx context.Context, rawSRT string, requestedSAT *int, metadata []byte) (string, string, int, store.Subscriber, pgtype.UUID, error) {
	now := time.Now().UTC()
	row, err := s.queries.RotateSubscriberRefreshToken(ctx, store.RotateSubscriberRefreshTokenParams{
		TokenHash: hashToken(rawSRT),
		Now:       pgtype.Timestamptz{Time: now, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", 0, store.Subscriber{}, pgtype.UUID{}, ErrInvalidRefreshToken
	}
	if err != nil {
		return "", "", 0, store.Subscriber{}, pgtype.UUID{}, fmt.Errorf("rotate refresh token: %w", err)
	}
	subscriber, err := s.queries.GetSubscriberByIDIncludingArchived(ctx, store.GetSubscriberByIDIncludingArchivedParams{
		ID:        row.SubscriberID,
		ProjectID: row.ProjectID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", 0, store.Subscriber{}, pgtype.UUID{}, ErrInvalidRefreshToken
	}
	if err != nil {
		return "", "", 0, store.Subscriber{}, pgtype.UUID{}, fmt.Errorf("load subscriber for rotation: %w", err)
	}
	sat, newRawSRT, effectiveSAT, err := s.issuePair(
		ctx,
		subscriber,
		row.ProjectID,
		effectiveExpiry(requestedSAT, DefaultAccessExpiry, MaxAccessExpiry),
		DefaultRefreshExpiry,
		metadata,
	)
	if err != nil {
		return "", "", 0, store.Subscriber{}, pgtype.UUID{}, err
	}
	return sat, newRawSRT, effectiveSAT, subscriber, row.ProjectID, nil
}

func (s *Service) RevokeAll(ctx context.Context, projectID pgtype.UUID, subscriberID pgtype.UUID) (int64, error) {
	count, err := s.queries.RevokeAllSubscriberRefreshTokens(ctx, store.RevokeAllSubscriberRefreshTokensParams{
		Now:          pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		ProjectID:    projectID,
		SubscriberID: subscriberID,
	})
	if err != nil {
		return 0, fmt.Errorf("revoke refresh tokens: %w", err)
	}
	return count, nil
}

func (s *Service) VerifySAT(ctx context.Context, rawToken string) (Claims, store.Subscriber, error) {
	if len(rawToken) <= len(SATPrefix) || rawToken[:len(SATPrefix)] != SATPrefix {
		return Claims{}, store.Subscriber{}, ErrInvalidToken
	}
	compact := rawToken[len(SATPrefix):]
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithAudience(Audience),
		jwt.WithIssuer(Issuer),
		jwt.WithExpirationRequired(),
	)
	var claims satClaims
	parsed, err := parser.ParseWithClaims(compact, &claims, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method %v", token.Header["alg"])
		}
		return s.secret, nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return Claims{}, store.Subscriber{}, ErrTokenExpired
		}
		return Claims{}, store.Subscriber{}, ErrInvalidToken
	}
	if !parsed.Valid {
		return Claims{}, store.Subscriber{}, ErrInvalidToken
	}
	if claims.Type != TokenTypeSAT {
		return Claims{}, store.Subscriber{}, ErrInvalidToken
	}
	scopeOK := false
	for _, scope := range claims.Scope {
		if scope == ScopeInApp {
			scopeOK = true
			break
		}
	}
	if !scopeOK {
		return Claims{}, store.Subscriber{}, ErrInvalidToken
	}
	var subscriberID pgtype.UUID
	if err := subscriberID.Scan(claims.Subject); err != nil {
		return Claims{}, store.Subscriber{}, ErrInvalidToken
	}
	var projectID pgtype.UUID
	if err := projectID.Scan(claims.Pid); err != nil {
		return Claims{}, store.Subscriber{}, ErrInvalidToken
	}
	subscriber, err := s.queries.GetSubscriberByIDIncludingArchived(ctx, store.GetSubscriberByIDIncludingArchivedParams{
		ID:        subscriberID,
		ProjectID: projectID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Claims{}, store.Subscriber{}, ErrInvalidToken
	}
	if err != nil {
		return Claims{}, store.Subscriber{}, ErrInvalidToken
	}
	var archivedAt *time.Time
	if subscriber.ArchivedAt.Valid {
		archivedAt = &subscriber.ArchivedAt.Time
	}
	if !lifecycle.SubscriberAccessAllowed(subscriber.IsActive, archivedAt) {
		return Claims{}, store.Subscriber{}, ErrInvalidToken
	}
	audience := ""
	if len(claims.Audience) > 0 {
		audience = claims.Audience[0]
	}
	result := Claims{
		SubscriberID: subscriberID,
		ProjectID:    projectID,
		ExternalID:   subscriber.ExternalID,
		Audience:     audience,
		Issuer:       claims.Issuer,
		Scope:        append([]string(nil), claims.Scope...),
		Type:         claims.Type,
	}
	if claims.IssuedAt != nil {
		result.IssuedAt = claims.IssuedAt.Time
	}
	if claims.ExpiresAt != nil {
		result.ExpiresAt = claims.ExpiresAt.Time
	}
	return result, subscriber, nil
}
