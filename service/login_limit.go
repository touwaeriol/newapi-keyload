package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/touwaeriol/newapi-keyload/common"
)

// Login failure limiting: failed password attempts are counted per username and per client IP in a
// fixed window (LoginFailLimitWindowMinutes). A username is locked after LoginFailLimitCount
// failures; an IP after 4 times that many (it may be shared by several users behind one NAT).
// Counters live in Redis; without Redis an in-process map is used (single instance only).

const loginFailIPFactor = 4

type loginFailCounter struct {
	count     int64
	expiresAt time.Time
}

var (
	localLoginFailMu sync.Mutex
	localLoginFails  = map[string]*loginFailCounter{}
)

func loginFailKeys(username string, ip string) (userKey string, ipKey string) {
	return "login_fail:user:" + strings.ToLower(strings.TrimSpace(username)), "login_fail:ip:" + ip
}

// LoginLocked reports whether further login attempts for this username / IP must be refused.
func LoginLocked(ctx context.Context, username string, ip string) bool {
	limit := int64(GetOptionInt(OptionLoginFailLimitCount))
	userKey, ipKey := loginFailKeys(username, ip)
	return loginFailCount(ctx, userKey) >= limit || loginFailCount(ctx, ipKey) >= limit*loginFailIPFactor
}

// RecordLoginFailure counts one failed attempt for the username and the IP.
func RecordLoginFailure(ctx context.Context, username string, ip string) {
	window := time.Duration(GetOptionInt(OptionLoginFailLimitMinutes)) * time.Minute
	userKey, ipKey := loginFailKeys(username, ip)
	for _, key := range []string{userKey, ipKey} {
		if common.RedisEnabled {
			pipe := common.RDB.TxPipeline()
			pipe.Incr(ctx, key)
			pipe.ExpireNX(ctx, key, window)
			if _, err := pipe.Exec(ctx); err != nil {
				common.SysError("login limit: redis error: " + err.Error())
			}
			continue
		}
		localLoginFailMu.Lock()
		counter := localLoginFails[key]
		if counter == nil || time.Now().After(counter.expiresAt) {
			counter = &loginFailCounter{expiresAt: time.Now().Add(window)}
			localLoginFails[key] = counter
		}
		counter.count++
		localLoginFailMu.Unlock()
	}
}

// ClearLoginFailures resets the username counter after a successful login.
func ClearLoginFailures(ctx context.Context, username string) {
	userKey, _ := loginFailKeys(username, "")
	if common.RedisEnabled {
		if err := common.RDB.Del(ctx, userKey).Err(); err != nil {
			common.SysError("login limit: redis error: " + err.Error())
		}
		return
	}
	localLoginFailMu.Lock()
	delete(localLoginFails, userKey)
	localLoginFailMu.Unlock()
}

func loginFailCount(ctx context.Context, key string) int64 {
	if common.RedisEnabled {
		count, err := common.RDB.Get(ctx, key).Int64()
		if err != nil {
			if !errors.Is(err, redis.Nil) {
				common.SysError("login limit: redis error: " + err.Error())
			}
			return 0
		}
		return count
	}
	localLoginFailMu.Lock()
	defer localLoginFailMu.Unlock()
	counter := localLoginFails[key]
	if counter == nil {
		return 0
	}
	if time.Now().After(counter.expiresAt) {
		delete(localLoginFails, key)
		return 0
	}
	return counter.count
}
