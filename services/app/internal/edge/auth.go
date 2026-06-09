// auth.go establishes the caller's identity: verify the bearer token once
// at the edge, consult the revocation Bloom filter, and put the Principal in
// the request context for handlers.
package edge

import (
	"net/http"
	"strings"

	"github.com/developernajib/lynk-rest/services/app/internal/platform/auth"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/jwt"
)

// Authenticator verifies bearer tokens and consults the blacklist.
type Authenticator struct {
	verifier  *jwt.Verifier
	blacklist *TokenBlacklist
}

// NewAuthenticator builds the authenticator. verifier may be nil in
// development (no public key configured), in which case requests pass
// through anonymous.
func NewAuthenticator(verifier *jwt.Verifier, blacklist *TokenBlacklist) *Authenticator {
	return &Authenticator{verifier: verifier, blacklist: blacklist}
}

// Middleware establishes identity when a valid token is presented.
// Anonymous requests pass through: public routes must work without a token,
// and per-handler guards decide what requires a principal.
func (a *Authenticator) Middleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := bearerToken(r)
			if token == "" || a.verifier == nil {
				next.ServeHTTP(w, r)
				return
			}

			claims, err := a.verifier.Verify(token)
			if err != nil {
				// Presented but invalid: continue anonymously without
				// leaking why verification failed.
				next.ServeHTTP(w, r)
				return
			}

			// Bloom filter first, Redis only on "possibly revoked".
			if a.blacklist != nil && a.blacklist.IsRevoked(r.Context(), claims.ID) {
				http.Error(w, "token revoked", http.StatusUnauthorized)
				return
			}

			p := auth.Principal{
				UserID:    claims.Subject,
				Role:      claims.Role,
				TokenType: string(claims.TokenType),
			}
			next.ServeHTTP(w, r.WithContext(auth.IntoContext(r.Context(), p)))
		})
	}
}

func bearerToken(r *http.Request) string {
	header := r.Header.Get("Authorization")
	if remainder, found := strings.CutPrefix(header, "Bearer "); found {
		return remainder
	}
	if remainder, found := strings.CutPrefix(header, "bearer "); found {
		return remainder
	}
	return ""
}
