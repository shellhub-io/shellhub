package services

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mileusna/useragent"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

// UserSessionService lists and ends a person's console sign-ins, the sessions their tokens name.
type UserSessionService interface {
	// ListUserSessions returns userID's live sessions, newest first, marking the one with
	// currentID as the caller's own. It returns the store's error.
	ListUserSessions(ctx context.Context, userID, currentID string) ([]responses.UserSession, error)
	// DeleteUserSession ends userID's session with id, so the tokens naming it are refused from
	// the next request on. It returns [ErrUserSessionNotFound] when userID has no live or ended
	// session with id, and the store's error.
	DeleteUserSession(ctx context.Context, userID, id string) error
	// DeleteOtherUserSessions ends every session of userID but the one with currentID. It returns
	// the store's error.
	DeleteOtherUserSessions(ctx context.Context, userID, currentID string) error
	// DeleteEndedUserSessions deletes the sessions that expired or whose person's tokens were
	// revoked since, and returns how many it deleted with the store's error.
	DeleteEndedUserSessions(ctx context.Context) (int64, error)
}

const (
	userSessionCacheTTL      = 5 * time.Minute
	userSessionTouchInterval = time.Minute
)

func userSessionKey(id string) string      { return "user-session/" + id }
func userSessionTouchKey(id string) string { return "user-session-touch/" + id }

func (s *service) createUserSession(ctx context.Context, user *models.User, tokenVersion int, now time.Time, impersonated bool, impersonatedBy string) (*models.UserSession, error) {
	userAgent, remoteIP := authctx.RequestOrigin(ctx)
	userAgent = boundUserAgent(userAgent)

	session := &models.UserSession{
		UserID:         user.ID,
		TokenVersion:   tokenVersion,
		UserAgent:      userAgent,
		RemoteIP:       remoteIP,
		Impersonated:   impersonated,
		ImpersonatedBy: impersonatedBy,
		CreatedAt:      now,
		LastSeenAt:     now,
		ExpiresAt:      now.Add(jwttoken.UserTokenTTL),
	}

	if err := s.store.UserSessionCreate(ctx, session); err != nil {
		return nil, NewErrUserSessionCreate(user.ID, err)
	}

	return session, nil
}

func impersonator(ctx context.Context) string {
	who, _ := identity.FromContext(ctx)

	return who.AdminID
}

func (s *service) extendUserSession(ctx context.Context, id string, now time.Time) error {
	err := s.store.UserSessionExtend(ctx, id, now.Add(jwttoken.UserTokenTTL))
	if errors.Is(err, store.ErrNoDocuments) {
		return NewErrAuthUnathorized(err)
	}

	return err
}

func (s *service) abandonUserSession(ctx context.Context, userID, id string) {
	if err := s.store.UserSessionDelete(context.WithoutCancel(ctx), userID, id); err != nil {
		log.WithError(err).WithField("session_id", id).Warn("failed to delete the session of a sign-in that failed")
	}
}

func boundUserAgent(userAgent string) string {
	userAgent = strings.ToValidUTF8(userAgent, "")
	if utf8.RuneCountInString(userAgent) <= models.UserSessionUserAgentMaxLength {
		return userAgent
	}

	return string([]rune(userAgent)[:models.UserSessionUserAgentMaxLength])
}

func (s *service) authUserSession(ctx context.Context, id string, user *models.User) error {
	now := s.clock.Now()

	session, fromCache, err := s.cachedUserSession(ctx, id)
	if err == nil && fromCache && !session.ExpiresAt.After(now) {
		session, err = s.store.UserSessionGet(ctx, id)
	}

	if errors.Is(err, store.ErrNoDocuments) {
		return NewErrAuthUnathorized(err)
	}

	if err != nil {
		return err
	}

	if session.UserID != user.ID || session.TokenVersion != user.TokenVersion || !session.ExpiresAt.After(now) {
		return NewErrAuthUnathorized(nil)
	}

	s.touchUserSession(ctx, id, now)

	return nil
}

func (s *service) cachedUserSession(ctx context.Context, id string) (*models.UserSession, bool, error) {
	cached := new(models.UserSession)
	if err := s.cache.Get(ctx, userSessionKey(id), cached); err != nil {
		log.WithError(err).WithField("session_id", id).Warn("failed to read a user session from the cache")
	}

	if cached.ID == id {
		return cached, true, nil
	}

	session, err := s.store.UserSessionGet(ctx, id)
	if err != nil {
		return nil, false, err
	}

	if _, err := s.cache.SetNX(ctx, userSessionKey(id), session, userSessionCacheTTL); err != nil {
		log.WithError(err).WithField("session_id", id).Warn("failed to cache a user session")
	}

	return session, false, nil
}

func (s *service) forgetUserSession(ctx context.Context, id string) {
	if err := s.cache.Set(ctx, userSessionKey(id), new(models.UserSession), userSessionCacheTTL); err != nil {
		log.WithError(err).WithField("session_id", id).Warn("failed to forget a cached user session")
	}
}

func (s *service) touchUserSession(ctx context.Context, id string, now time.Time) {
	set, err := s.cache.SetNX(ctx, userSessionTouchKey(id), true, userSessionTouchInterval)
	if err != nil {
		log.WithError(err).WithField("session_id", id).Warn("failed to gate a user session's use")
	}

	if err != nil || !set {
		return
	}

	if err := s.store.UserSessionTouch(ctx, id, now); err != nil {
		log.WithError(err).WithField("session_id", id).Warn("failed to record a user session's use")
	}
}

func (s *service) ListUserSessions(ctx context.Context, userID, currentID string) ([]responses.UserSession, error) {
	sessions, err := s.store.UserSessionList(ctx, userID, s.clock.Now())
	if err != nil {
		return nil, err
	}

	views := make([]responses.UserSession, 0, len(sessions))
	for i := range sessions {
		ua := useragent.Parse(sessions[i].UserAgent)
		views = append(views, responses.UserSession{
			ID:           sessions[i].ID,
			Browser:      ua.Name,
			OS:           ua.OS,
			RemoteIP:     sessions[i].RemoteIP,
			Impersonated: sessions[i].Impersonated,
			Current:      sessions[i].ID == currentID,
			CreatedAt:    sessions[i].CreatedAt,
			LastSeenAt:   sessions[i].LastSeenAt,
		})
	}

	return views, nil
}

func (s *service) DeleteUserSession(ctx context.Context, userID, id string) error {
	if err := s.store.UserSessionDelete(ctx, userID, id); err != nil {
		if errors.Is(err, store.ErrNoDocuments) {
			return NewErrUserSessionNotFound(id, err)
		}

		return err
	}

	s.forgetUserSession(ctx, id)

	return nil
}

func (s *service) DeleteOtherUserSessions(ctx context.Context, userID, currentID string) error {
	ids, err := s.store.UserSessionDeleteOthers(ctx, userID, currentID)
	if err != nil {
		return err
	}

	for _, id := range ids {
		s.forgetUserSession(ctx, id)
	}

	return nil
}

func (s *service) DeleteEndedUserSessions(ctx context.Context) (int64, error) {
	return s.store.UserSessionDeleteEnded(ctx, s.clock.Now())
}
