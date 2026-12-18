package auth

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"livestock-monitor/internal/domain"
)

var (
	// ErrInvalidToken indicates a malformed, untrusted, or expired JWT.
	ErrInvalidToken = errors.New("invalid or expired token")
	// ErrInvalidCredentials indicates wrong email/username or password.
	ErrInvalidCredentials = errors.New("invalid credentials")
)

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type jwtClaims struct {
	Sub         string      `json:"sub"`
	DisplayName string      `json:"name"`
	Role        domain.Role `json:"role"`
	TenantID    string      `json:"tid"`
	Allowed     []string    `json:"farms,omitempty"`
	Iat         int64       `json:"iat"`
	Exp         int64       `json:"exp"`
}

// TokenManager signs and verifies HS256 JWT tokens using pure Go stdlib.
type TokenManager struct {
	secret []byte
	nowFn  func() time.Time
}

// NewTokenManager builds an HS256 TokenManager from secret. If secret is empty,
// a random ephemeral 32-byte key is generated for the current process.
func NewTokenManager(secret string) *TokenManager {
	key := []byte(strings.TrimSpace(secret))
	if len(key) < 16 {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err == nil {
			key = buf
		} else {
			key = []byte("ephemeral-fallback-dev-signing-key-32b")
		}
	}
	return &TokenManager{
		secret: key,
		nowFn:  func() time.Time { return time.Now().UTC() },
	}
}

// Sign creates an HS256 JWT representing user valid for ttl.
func (m *TokenManager) Sign(user domain.UserContext, ttl time.Duration) (string, error) {
	if m == nil || len(m.secret) == 0 {
		return "", errors.New("token manager not configured")
	}
	if ttl <= 0 {
		ttl = 12 * time.Hour
	}
	now := m.nowFn().UTC()
	hdrBytes, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	claims := jwtClaims{
		Sub:         user.UserID,
		DisplayName: user.DisplayName,
		Role:        user.Role,
		TenantID:    user.TenantID,
		Allowed:     append([]string(nil), user.AllowedFarmIDs...),
		Iat:         now.Unix(),
		Exp:         now.Add(ttl).Unix(),
	}
	if claims.TenantID == "" {
		claims.TenantID = DefaultTenantID
	}
	claimBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	unsigned := enc.EncodeToString(hdrBytes) + "." + enc.EncodeToString(claimBytes)
	sig := signHS256(unsigned, m.secret)
	return unsigned + "." + enc.EncodeToString(sig), nil
}

// Verify parses and validates an HS256 JWT signature and expiration timestamp.
func (m *TokenManager) Verify(token string) (domain.UserContext, error) {
	if m == nil || len(m.secret) == 0 {
		return domain.UserContext{}, ErrInvalidToken
	}
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return domain.UserContext{}, ErrInvalidToken
	}
	enc := base64.RawURLEncoding
	hdrRaw, err := enc.DecodeString(parts[0])
	if err != nil {
		return domain.UserContext{}, ErrInvalidToken
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrRaw, &hdr); err != nil || hdr.Alg != "HS256" || hdr.Typ != "JWT" {
		return domain.UserContext{}, ErrInvalidToken
	}

	expectedSig := signHS256(parts[0]+"."+parts[1], m.secret)
	gotSig, err := enc.DecodeString(parts[2])
	if err != nil || subtle.ConstantTimeCompare(gotSig, expectedSig) != 1 {
		return domain.UserContext{}, ErrInvalidToken
	}

	claimRaw, err := enc.DecodeString(parts[1])
	if err != nil {
		return domain.UserContext{}, ErrInvalidToken
	}
	var claims jwtClaims
	if err := json.Unmarshal(claimRaw, &claims); err != nil {
		return domain.UserContext{}, ErrInvalidToken
	}
	if claims.Exp <= m.nowFn().UTC().Unix() || !isKnownRole(claims.Role) || claims.Sub == "" {
		return domain.UserContext{}, ErrInvalidToken
	}
	return domain.UserContext{
		UserID:         claims.Sub,
		DisplayName:    claims.DisplayName,
		Role:           claims.Role,
		TenantID:       claims.TenantID,
		AllowedFarmIDs: claims.Allowed,
	}, nil
}

func signHS256(data string, secret []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

// shortcut: PBKDF2-HMAC-SHA256 stdlib (210k iter); upgrade to Argon2id when golang.org/x/crypto is added.
const pbkdf2Iterations = 210000

// HashPassword produces an OWASP PBKDF2-HMAC-SHA256 hash encoded as "pbkdf2-sha256:<iter>:<saltHex>:<hashHex>".
func HashPassword(pass string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	digest, err := pbkdf2.Key(sha256.New, pass, salt, pbkdf2Iterations, 32)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("pbkdf2-sha256:%d:%s:%s", pbkdf2Iterations, hex.EncodeToString(salt), hex.EncodeToString(digest))
}

// VerifyPassword verifies pass against an encoded PBKDF2-HMAC-SHA256 hash in constant time.
func VerifyPassword(pass, encoded string) bool {
	parts := strings.Split(encoded, ":")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 10000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := hex.DecodeString(parts[3])
	if err != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pass, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

// UserRecord stores an authenticated user account and its RBAC farm scope.
type UserRecord struct {
	ID           string
	Email        string
	PasswordHash string
	Context      domain.UserContext
}

// UserStore holds configured accounts for password login.
type UserStore struct {
	mu    sync.RWMutex
	users map[string]UserRecord
}

// NewUserStoreFromEnv seeds accounts from ADMIN_EMAIL / ADMIN_PASSWORD (when set)
// plus local development operator accounts when ADMIN_EMAIL is unset.
func NewUserStoreFromEnv() *UserStore {
	us := &UserStore{
		users: make(map[string]UserRecord),
	}
	adminEmail := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	adminPass := os.Getenv("ADMIN_PASSWORD")
	if adminEmail != "" && adminPass != "" {
		us.AddUser(UserRecord{
			ID:           "usr-admin-01",
			Email:        adminEmail,
			PasswordHash: HashPassword(adminPass),
			Context: domain.UserContext{
				UserID:      "usr-admin-01",
				DisplayName: adminEmail,
				Role:        domain.RoleSystemOwner,
				TenantID:    DefaultTenantID,
			},
		})
		return us
	}

	// Default non-production demo account when ADMIN_PASSWORD is not configured.
	us.AddUser(UserRecord{
		ID:           "usr-sysowner-01",
		Email:        "demo-owner@local.invalid",
		PasswordHash: HashPassword("demo-local-only"),
		Context: domain.UserContext{
			UserID:      "usr-sysowner-01",
			DisplayName: "System Owner (Demo)",
			Role:        domain.RoleSystemOwner,
			TenantID:    DefaultTenantID,
		},
	})
	return us
}

// AddUser inserts or updates a user account keyed by lowercase email.
func (s *UserStore) AddUser(u UserRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[strings.ToLower(strings.TrimSpace(u.Email))] = u
}

// Authenticate verifies email and password and returns the user's RBAC context.
func (s *UserStore) Authenticate(email, password string) (domain.UserContext, error) {
	if s == nil {
		return domain.UserContext{}, ErrInvalidCredentials
	}
	s.mu.RLock()
	rec, ok := s.users[strings.ToLower(strings.TrimSpace(email))]
	s.mu.RUnlock()
	if !ok || !VerifyPassword(password, rec.PasswordHash) {
		return domain.UserContext{}, ErrInvalidCredentials
	}
	return rec.Context, nil
}
