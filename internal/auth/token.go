package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt-server/internal/domain"
)

const (
	APITokenPrefix  = "xamt_cli_"
	APITokenContext = "api_client"
	APITokenMaxAge  = 30 * 24 * time.Hour
)

type VerifiedSession struct {
	User      domain.UserDTO
	Bio       *string
	TokenHash string // Lowercase hex SHA-256 hash used as WS session key
}

type TokenStore struct {
	pool *pgxpool.Pool
}

func NewTokenStore(pool *pgxpool.Pool) *TokenStore {
	return &TokenStore{pool: pool}
}

func HashToken(rawToken string) []byte {
	sum := sha256.Sum256([]byte(rawToken))
	return sum[:]
}

func HashTokenHex(rawToken string) string {
	return hex.EncodeToString(HashToken(rawToken))
}

func (s *TokenStore) IssueAPIToken(ctx context.Context, userID string) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	rawToken := APITokenPrefix + base64.RawURLEncoding.EncodeToString(buf)
	hash := HashToken(rawToken)
	now := time.Now().UTC()

	const q = `
		INSERT INTO users_tokens (id, user_id, token, context, authenticated_at, inserted_at)
		VALUES ($1, $2, $3, $4, $5, $5)
	`
	if _, err := s.pool.Exec(ctx, q, uuid.NewString(), userID, hash, APITokenContext, now); err != nil {
		return "", err
	}
	return rawToken, nil
}

func (s *TokenStore) VerifyAPIToken(ctx context.Context, rawToken string) (*VerifiedSession, error) {
	rawToken = strings.TrimSpace(rawToken)
	if !strings.HasPrefix(rawToken, APITokenPrefix) {
		return nil, errors.New("invalid token prefix")
	}

	hash := HashToken(rawToken)
	cutoff := time.Now().UTC().Add(-APITokenMaxAge)

	const q = `
		SELECT u.id, u.username, COALESCE(u.display_name, ''), u.avatar,
		       u.bio, u.status_emoji, u.status_text, u.global_role, u.is_bot
		FROM users_tokens t
		JOIN users u ON u.id = t.user_id
		WHERE t.token = $1
		  AND t.context = $2
		  AND t.inserted_at > $3
		LIMIT 1
	`

	var sess VerifiedSession
	err := s.pool.QueryRow(ctx, q, hash, APITokenContext, cutoff).Scan(
		&sess.User.ID,
		&sess.User.Username,
		&sess.User.DisplayName,
		&sess.User.Avatar,
		&sess.Bio,
		&sess.User.StatusEmoji,
		&sess.User.StatusText,
		&sess.User.GlobalRole,
		&sess.User.IsBot,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.New("unauthorized")
		}
		return nil, err
	}

	if sess.User.DisplayName == "" {
		sess.User.DisplayName = sess.User.Username
	}
	sess.TokenHash = hex.EncodeToString(hash)
	return &sess, nil
}

func (s *TokenStore) RevokeSingle(ctx context.Context, rawToken string) (string, error) {
	hash := HashToken(rawToken)
	const q = `DELETE FROM users_tokens WHERE token = $1 AND context = $2`
	_, err := s.pool.Exec(ctx, q, hash, APITokenContext)
	return hex.EncodeToString(hash), err
}

func (s *TokenStore) RevokeAllForUser(ctx context.Context, userID string) ([]string, error) {
	const q = `
		DELETE FROM users_tokens
		WHERE user_id = $1 AND context IN ('session', 'api_client')
		RETURNING context, token
	`
	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var apiHashes []string
	for rows.Next() {
		var ctxName string
		var tok []byte
		if err := rows.Scan(&ctxName, &tok); err != nil {
			return nil, err
		}
		if ctxName == APITokenContext {
			apiHashes = append(apiHashes, hex.EncodeToString(tok))
		}
	}
	return apiHashes, rows.Err()
}
