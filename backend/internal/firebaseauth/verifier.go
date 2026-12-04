// Package firebaseauth verifies Firebase Authentication ID tokens so the API
// can accept a Firebase sign-in and exchange it for its own session.
//
// Verification follows Firebase's documented rules for ID tokens: RS256
// signature from Google's securetoken certificates (selected by "kid"),
// aud = project ID, iss = https://securetoken.google.com/<project ID>,
// a non-empty sub, and valid exp/iat/auth_time.
package firebaseauth

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrInvalidToken covers every rejected ID token (bad signature, wrong
// project, expired, malformed). Callers must not reveal which check failed.
var ErrInvalidToken = errors.New("invalid firebase id token")

// GoogleCertsURL publishes the public keys that sign Firebase ID tokens.
const GoogleCertsURL = "https://www.googleapis.com/robot/v1/metadata/x509/securetoken@system.gserviceaccount.com"

// Identity is what the API trusts from a verified ID token.
type Identity struct {
	UID           string
	Email         string
	EmailVerified bool
	Name          string
}

// Verifier checks an ID token and returns the signed-in Firebase user.
type Verifier interface {
	Verify(ctx context.Context, idToken string) (Identity, error)
}

type firebaseClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	AuthTime      int64  `json:"auth_time"`
	jwt.RegisteredClaims
}

const clockSkew = 2 * time.Minute

func (c firebaseClaims) identity(projectID string, now time.Time) (Identity, error) {
	if !c.hasAudience(projectID) ||
		c.Issuer != "https://securetoken.google.com/"+projectID ||
		c.Subject == "" || len(c.Subject) > 128 ||
		c.ExpiresAt == nil || !now.Before(c.ExpiresAt.Add(clockSkew)) ||
		c.IssuedAt == nil || c.IssuedAt.After(now.Add(clockSkew)) ||
		c.AuthTime == 0 || time.Unix(c.AuthTime, 0).After(now.Add(clockSkew)) {
		return Identity{}, ErrInvalidToken
	}
	return Identity{
		UID:           c.Subject,
		Email:         strings.ToLower(strings.TrimSpace(c.Email)),
		EmailVerified: c.EmailVerified,
		Name:          strings.TrimSpace(c.Name),
	}, nil
}

// hasAudience reports whether aud contains exactly the project ID.
func (c firebaseClaims) hasAudience(projectID string) bool {
	for _, a := range c.Audience {
		if a == projectID {
			return true
		}
	}
	return false
}

// GoogleVerifier verifies production ID tokens against Google's certificates.
type GoogleVerifier struct {
	projectID string
	certsURL  string
	client    *http.Client
	now       func() time.Time

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	expires time.Time
}

// NewGoogleVerifier returns a verifier for the given Firebase project ID.
func NewGoogleVerifier(projectID string, client *http.Client) *GoogleVerifier {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &GoogleVerifier{projectID: projectID, certsURL: GoogleCertsURL, client: client, now: time.Now}
}

func (v *GoogleVerifier) Verify(ctx context.Context, idToken string) (Identity, error) {
	if v.projectID == "" || idToken == "" {
		return Identity{}, ErrInvalidToken
	}
	var claims firebaseClaims
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"RS256"}),
		// Time checks are done in identity() with an explicit clock.
		jwt.WithoutClaimsValidation(),
	)
	_, err := parser.ParseWithClaims(idToken, &claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, ErrInvalidToken
		}
		return v.key(ctx, kid)
	})
	if err != nil {
		return Identity{}, ErrInvalidToken
	}
	return claims.identity(v.projectID, v.now())
}

// key returns the certificate for kid, refreshing the cached set when it has
// expired or does not contain kid (Google rotates keys).
func (v *GoogleVerifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if k, ok := v.keys[kid]; ok && v.now().Before(v.expires) {
		return k, nil
	}
	keys, expires, err := v.fetch(ctx)
	if err != nil {
		return nil, err
	}
	v.keys, v.expires = keys, expires
	if k, ok := keys[kid]; ok {
		return k, nil
	}
	return nil, ErrInvalidToken
}

var maxAgeRe = regexp.MustCompile(`max-age=(\d+)`)

func (v *GoogleVerifier) fetch(ctx context.Context) (map[string]*rsa.PublicKey, time.Time, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.certsURL, nil)
	if err != nil {
		return nil, time.Time{}, err
	}
	res, err := v.client.Do(req)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("fetch firebase certificates: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, time.Time{}, fmt.Errorf("fetch firebase certificates: HTTP %d", res.StatusCode)
	}
	var pems map[string]string
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&pems); err != nil {
		return nil, time.Time{}, fmt.Errorf("decode firebase certificates: %w", err)
	}
	keys := make(map[string]*rsa.PublicKey, len(pems))
	for kid, p := range pems {
		block, _ := pem.Decode([]byte(p))
		if block == nil {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		if k, ok := cert.PublicKey.(*rsa.PublicKey); ok {
			keys[kid] = k
		}
	}
	if len(keys) == 0 {
		return nil, time.Time{}, errors.New("no usable firebase certificates")
	}
	ttl := time.Hour
	if m := maxAgeRe.FindStringSubmatch(res.Header.Get("Cache-Control")); m != nil {
		if s, err := strconv.Atoi(m[1]); err == nil && s > 0 {
			ttl = time.Duration(s) * time.Second
		}
	}
	return keys, v.now().Add(ttl), nil
}

// EmulatorVerifier accepts the unsigned tokens of the Firebase Auth Emulator.
// It must only be used for APP_ENV dev/test (enforced by config validation).
type EmulatorVerifier struct {
	ProjectID string
	Now       func() time.Time
}

func (v EmulatorVerifier) Verify(_ context.Context, idToken string) (Identity, error) {
	if v.ProjectID == "" || idToken == "" {
		return Identity{}, ErrInvalidToken
	}
	var claims firebaseClaims
	_, _, err := jwt.NewParser().ParseUnverified(idToken, &claims)
	if err != nil {
		return Identity{}, ErrInvalidToken
	}
	now := time.Now
	if v.Now != nil {
		now = v.Now
	}
	return claims.identity(v.ProjectID, now())
}
