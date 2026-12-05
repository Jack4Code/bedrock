package bedrock

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// contextKey is a custom type for context keys to avoid collisions
type contextKey string

const userIDKey contextKey = "userID"

// MinSecretLength is the shortest secret RequireAuth, GenerateJWT and
// ValidateJWT accept, in bytes. RFC 7518 section 3.2 requires an HS256 key at
// least as long as the hash output, 256 bits.
//
// The check exists mainly for the empty secret. HMAC accepts a zero-length
// key, so a service that reads its secret from an unset environment variable
// would otherwise sign and accept tokens anyone can forge.
const MinSecretLength = 32

// ErrInvalidSecret is returned by GenerateJWT and ValidateJWT, and is the
// panic value of RequireAuth, when the secret is shorter than
// MinSecretLength. Check for it with errors.Is.
var ErrInvalidSecret = errors.New("bedrock: JWT secret is too short")

// checkSecret rejects a secret too short to sign HS256 tokens safely.
func checkSecret(secret string) error {
	if len(secret) < MinSecretLength {
		return fmt.Errorf("%w: %d bytes, need at least %d", ErrInvalidSecret, len(secret), MinSecretLength)
	}
	return nil
}

// unauthorized is the response for a request RequireAuth rejects. RFC 6750
// section 3 requires a 401 to name the scheme in WWW-Authenticate.
func unauthorized(msg string) Response {
	return JSONWithHeaders(http.StatusUnauthorized,
		map[string]string{"error": msg},
		http.Header{"Www-Authenticate": {"Bearer"}})
}

// RequireAuth creates middleware that validates JWT tokens from the Authorization header.
// It expects the header format: "Authorization: Bearer <token>"
//
// If the token is valid, the user ID is added to the request context.
// If the token is invalid or missing, it returns a 401 Unauthorized response
// with a WWW-Authenticate: Bearer header.
//
// RequireAuth panics, with an error wrapping ErrInvalidSecret, if secret is
// shorter than MinSecretLength. Build the middleware during startup, so a
// missing or short secret stops the process before it serves anything rather
// than leaving every token forgeable or every request rejected.
//
// Usage:
//
//	auth := bedrock.RequireAuth(cfg.JWTSecret)
//	routes := []bedrock.Route{
//	    {
//	        Method: "GET",
//	        Path: "/api/protected",
//	        Handler: bedrock.Chain(myHandler, auth),
//	    },
//	}
func RequireAuth(secret string) Middleware {
	if err := checkSecret(secret); err != nil {
		panic(err)
	}
	return func(next Handler) Handler {
		return func(ctx context.Context, r *http.Request) Response {
			// Extract token from Authorization header
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				return unauthorized("missing authorization header")
			}

			// Expected format: "Bearer <token>"
			parts := strings.Split(authHeader, " ")
			if len(parts) != 2 || parts[0] != "Bearer" {
				return unauthorized("invalid authorization format")
			}

			token := parts[1]

			// Validate token and extract user ID
			userID, err := ValidateJWT(token, secret)
			if err != nil {
				return unauthorized("invalid token")
			}

			// Add user ID to context for downstream handlers
			ctx = WithUserID(ctx, userID)

			// Call next handler
			return next(ctx, r)
		}
	}
}

// GenerateJWT creates a signed JWT token for the given user ID.
// The token includes standard claims (subject, issued at, expiration).
//
// Parameters:
//   - userID: The user identifier to embed in the token (stored as "sub" claim)
//   - secret: The secret key used to sign the token, at least MinSecretLength bytes
//   - expiration: How long the token should be valid (e.g., 24 * time.Hour)
//
// Returns the signed token string or an error. The error wraps
// ErrInvalidSecret if the secret is too short.
//
// Example:
//
//	token, err := bedrock.GenerateJWT("user123", cfg.JWTSecret, 24*time.Hour)
func GenerateJWT(userID string, secret string, expiration time.Duration) (string, error) {
	if err := checkSecret(secret); err != nil {
		return "", err
	}
	now := time.Now()

	claims := jwt.RegisteredClaims{
		Subject:   userID,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(expiration)),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// ValidateJWT parses and validates a JWT token string, and returns the user ID
// from its "sub" claim.
//
// A token is accepted only if it is signed with HS256 using secret, carries an
// "exp" claim that has not passed, and has a non-empty "sub". A token with no
// expiry is rejected rather than treated as valid forever, and so is one
// signed with any other algorithm, HS384 and HS512 included. GenerateJWT
// produces tokens that meet all of these.
//
// Parameters:
//   - tokenString: The JWT token to validate
//   - secret: The secret key used to verify the signature, at least MinSecretLength bytes
//
// Returns the user ID or an error if the token is invalid. The error wraps
// ErrInvalidSecret if the secret is too short.
//
// Example:
//
//	userID, err := bedrock.ValidateJWT(token, cfg.JWTSecret)
func ValidateJWT(tokenString string, secret string) (string, error) {
	if err := checkSecret(secret); err != nil {
		return "", err
	}

	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(tokenString, &claims,
		func(*jwt.Token) (any, error) { return []byte(secret), nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return "", err
	}

	if claims.Subject == "" {
		return "", errors.New("missing user ID in token")
	}

	return claims.Subject, nil
}

// WithUserID adds a user ID to the request context.
// This is typically called by authentication middleware.
//
// Example:
//
//	ctx = bedrock.WithUserID(ctx, "user123")
func WithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

// GetUserID extracts the user ID from the request context.
// Returns the user ID and a boolean indicating if it was found.
//
// This should be called in handlers that are protected by RequireAuth middleware.
//
// Example:
//
//	func MyHandler(ctx context.Context, r *http.Request) bedrock.Response {
//	    userID, ok := bedrock.GetUserID(ctx)
//	    if !ok {
//	        return bedrock.JSON(500, map[string]string{"error": "user not found"})
//	    }
//	    // Use userID...
//	}
func GetUserID(ctx context.Context) (string, bool) {
	userID, ok := ctx.Value(userIDKey).(string)
	return userID, ok
}
