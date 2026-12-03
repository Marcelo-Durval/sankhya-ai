package migrations

import (
	"os"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Ajustes do PocketBase: proxy confiável (IP real do cliente atrás do Caddy do Hub) e rate limit.
func init() {
	m.Register(func(app core.App) error {
		s := app.Settings()

		if h := strings.TrimSpace(os.Getenv("PB_TRUSTED_PROXY_HEADER")); h != "" {
			s.TrustedProxy.Headers = []string{h}
			s.TrustedProxy.UseLeftmostIP = true
		}

		s.RateLimits.Enabled = true
		s.RateLimits.Rules = []core.RateLimitRule{
			{Label: "*:auth", MaxRequests: 10, Duration: 60},
			{Label: "*:create", MaxRequests: 60, Duration: 60},
			{Label: "/api/", MaxRequests: 600, Duration: 60},
		}

		return app.Save(s)
	}, nil)
}
