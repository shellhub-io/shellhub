package oauth

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"
	log "github.com/sirupsen/logrus"
)

type addressLimit struct {
	name   string
	count  int64
	window time.Duration
}

var (
	registerLimit  = addressLimit{name: "register", count: 60, window: time.Hour}
	authorizeLimit = addressLimit{name: "authorize", count: 120, window: 10 * time.Minute}
)

func (s *Server) pastLimit(c *echo.Context, limit addressLimit) (retryAfter time.Duration, past bool) {
	now := s.clock.Now()
	window := now.UnixNano() / int64(limit.window)
	key := "oauth-limit/" + limit.name + "/" + c.RealIP() + "/" + strconv.FormatInt(window, 10)

	count, err := s.cache.IncrBy(c.Request().Context(), key, 1, limit.window)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			log.WithError(err).WithField("endpoint", limit.name).Warn("failed to count an anonymous OAuth request against its address's limit")
		}

		return 0, false
	}

	return time.Unix(0, (window+1)*int64(limit.window)).Sub(now), count > limit.count
}

func retryIn(c *echo.Context, retryAfter time.Duration) {
	c.Response().Header().Set("Retry-After", strconv.FormatInt(int64((retryAfter+time.Second-1)/time.Second), 10))
}

func (s *Server) limitedAuthorize(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		retryAfter, past := s.pastLimit(c, authorizeLimit)
		if !past {
			return next(c)
		}

		retryIn(c, retryAfter)

		return c.String(http.StatusTooManyRequests, "Too many sign-in requests came from this address. Try again in a few minutes.")
	}
}

func (s *Server) limitedRegister(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		retryAfter, past := s.pastLimit(c, registerLimit)
		if !past {
			return next(c)
		}

		retryIn(c, retryAfter)

		return c.JSON(http.StatusTooManyRequests, oauthError{Error: "too_many_requests", Description: "Too many registrations came from this address. Try again later."})
	}
}
