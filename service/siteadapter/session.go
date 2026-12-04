package siteadapter

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/touwaeriol/newapi-keyload/common"
)

// Session is a logged-in remote session (password auth).
type Session struct {
	UserID      int    `json:"user_id"`
	AccessToken string `json:"access_token,omitempty"` // newer new-api: Authorization: Bearer
	Cookie      string `json:"cookie,omitempty"`       // "name=value; name2=value2"
	ExpiresAt   int64  `json:"expires_at"`             // unix seconds
}

func (s *Session) valid(now time.Time) bool {
	return s != nil && (s.AccessToken != "" || s.Cookie != "") && now.Unix() < s.ExpiresAt
}

// SessionStore caches remote sessions per site.
type SessionStore interface {
	Get(ctx context.Context, siteID int) (*Session, error)
	Set(ctx context.Context, siteID int, s *Session) error
	Delete(ctx context.Context, siteID int) error
}

// DefaultSessionStore uses Redis when enabled, otherwise process memory.
func DefaultSessionStore() SessionStore {
	if common.RedisEnabled && common.RDB != nil {
		return RedisSessionStore{}
	}
	return defaultMemoryStore
}

var defaultMemoryStore = NewMemorySessionStore()

// MemorySessionStore keeps sessions in process memory.
type MemorySessionStore struct {
	mu       sync.Mutex
	sessions map[int]Session
}

func NewMemorySessionStore() *MemorySessionStore {
	return &MemorySessionStore{sessions: map[int]Session{}}
}

func (m *MemorySessionStore) Get(_ context.Context, siteID int) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[siteID]
	if !ok {
		return nil, nil
	}
	return &s, nil
}

func (m *MemorySessionStore) Set(_ context.Context, siteID int, s *Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[siteID] = *s
	return nil
}

func (m *MemorySessionStore) Delete(_ context.Context, siteID int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, siteID)
	return nil
}

// RedisSessionStore keeps sessions in Redis, encrypted with CRYPTO_SECRET, expiring with the session.
type RedisSessionStore struct{}

func redisSessionKey(siteID int) string {
	return "keyload:site_session:" + strconv.Itoa(siteID)
}

func (RedisSessionStore) Get(ctx context.Context, siteID int) (*Session, error) {
	raw, err := common.RDB.Get(ctx, redisSessionKey(siteID)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, err
	}
	plain, err := common.DecryptSecret(raw)
	if err != nil {
		return nil, err
	}
	s := &Session{}
	if err := common.UnmarshalJsonStr(plain, s); err != nil {
		return nil, err
	}
	return s, nil
}

func (RedisSessionStore) Set(ctx context.Context, siteID int, s *Session) error {
	b, err := common.Marshal(s)
	if err != nil {
		return err
	}
	encrypted, err := common.EncryptSecret(string(b))
	if err != nil {
		return err
	}
	ttl := time.Until(time.Unix(s.ExpiresAt, 0))
	if ttl <= 0 {
		return nil
	}
	return common.RDB.Set(ctx, redisSessionKey(siteID), encrypted, ttl).Err()
}

func (RedisSessionStore) Delete(ctx context.Context, siteID int) error {
	return common.RDB.Del(ctx, redisSessionKey(siteID)).Err()
}
