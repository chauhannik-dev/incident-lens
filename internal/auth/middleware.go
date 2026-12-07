package auth

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/auth0/go-jwt-middleware/v2/jwks"
	"github.com/auth0/go-jwt-middleware/v2/validator"
	"github.com/gin-gonic/gin"
)

const ownerKey = "ownerSub"

func NewMiddleware(domain, audience string) (gin.HandlerFunc, error) {
	issuer := strings.TrimRight(domain, "/")
	if !strings.HasPrefix(issuer, "https://") {
		issuer = "https://" + issuer
	}
	issuer += "/"
	issuerURL, err := url.Parse(issuer)
	if err != nil || issuerURL.Scheme != "https" || issuerURL.Host == "" || issuerURL.Path != "/" || issuerURL.RawQuery != "" || issuerURL.Fragment != "" {
		return nil, fmt.Errorf("AUTH0_DOMAIN must be an HTTPS domain")
	}

	provider := jwks.NewCachingProvider(issuerURL, 5*time.Minute)
	jwtValidator, err := validator.New(provider.KeyFunc, validator.RS256, issuerURL.String(), []string{audience})
	if err != nil {
		return nil, fmt.Errorf("configure Auth0 token validation: %w", err)
	}

	return func(c *gin.Context) {
		authorization := c.GetHeader("Authorization")
		parts := strings.SplitN(authorization, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" || strings.TrimSpace(parts[1]) == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}
		validated, err := jwtValidator.ValidateToken(c.Request.Context(), parts[1])
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid bearer token"})
			return
		}
		claims, ok := validated.(*validator.ValidatedClaims)
		if !ok || strings.TrimSpace(claims.RegisteredClaims.Subject) == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "token has no subject"})
			return
		}
		c.Set(ownerKey, claims.RegisteredClaims.Subject)
		c.Next()
	}, nil
}

func OwnerSub(c *gin.Context) string {
	return c.GetString(ownerKey)
}
