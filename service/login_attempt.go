package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// The attempt that reaches the limit restarts the expiry, so the pause always
// lasts the full duration. Later blocked attempts do not extend it.
const reserveLoginAttemptScript = `
local count = redis.call('INCR', KEYS[1])
local limit = tonumber(ARGV[1])
if count == 1 or count == limit or redis.call('TTL', KEYS[1]) < 0 then
  redis.call('EXPIRE', KEYS[1], ARGV[2])
end
if count > limit then
  return math.max(redis.call('TTL', KEYS[1]), 1)
end
return 0
`

type loginAttemptCounter struct {
	count     int
	expiresAt time.Time
}

// loginAttemptStore holds the counters of a single node without Redis.
var loginAttemptStore = struct {
	sync.Mutex
	counters  map[string]loginAttemptCounter
	nextSweep time.Time
}{counters: make(map[string]loginAttemptCounter)}

// LoginAttemptAccount names the account whose wrong passwords are counted. An
// existing account is identified by ID, so its username and every spelling of
// its email share one count. An unknown name gets its own count and behaves the
// same, and is hashed because people sometimes type a password into that field.
func LoginAttemptAccount(userID int, name string) string {
	if userID > 0 {
		return fmt.Sprintf("id:%d", userID)
	}
	name = strings.TrimSpace(name)
	if strings.Contains(name, "@") {
		name = strings.ToLower(name)
	}
	return "name:" + common.GenerateHMAC(name)
}

// ReserveLoginAttempt counts one password attempt. It returns the seconds to
// wait when the account has used up its attempts, and zero when it may proceed.
func ReserveLoginAttempt(ctx context.Context, account string) (int64, error) {
	if !common.LoginFailureLimitEnable {
		return 0, nil
	}
	if common.RedisEnabled {
		return common.RDB.Eval(ctx, reserveLoginAttemptScript, []string{loginAttemptKey(account)},
			common.LoginFailureLimitNum, common.LoginFailureLimitDuration).Int64()
	}

	now := time.Now()
	duration := time.Duration(common.LoginFailureLimitDuration) * time.Second
	loginAttemptStore.Lock()
	defer loginAttemptStore.Unlock()
	if now.After(loginAttemptStore.nextSweep) {
		for key, counter := range loginAttemptStore.counters {
			if !now.Before(counter.expiresAt) {
				delete(loginAttemptStore.counters, key)
			}
		}
		loginAttemptStore.nextSweep = now.Add(time.Minute)
	}
	counter := loginAttemptStore.counters[account]
	if !now.Before(counter.expiresAt) {
		counter = loginAttemptCounter{expiresAt: now.Add(duration)}
	}
	if counter.count >= common.LoginFailureLimitNum {
		return int64(counter.expiresAt.Sub(now)/time.Second) + 1, nil
	}
	counter.count++
	if counter.count == common.LoginFailureLimitNum {
		counter.expiresAt = now.Add(duration)
	}
	loginAttemptStore.counters[account] = counter
	return 0, nil
}

// ClearLoginAttempts forgets the account's wrong passwords.
func ClearLoginAttempts(ctx context.Context, account string) error {
	if common.RedisEnabled {
		return common.RDB.Del(ctx, loginAttemptKey(account)).Err()
	}
	loginAttemptStore.Lock()
	defer loginAttemptStore.Unlock()
	delete(loginAttemptStore.counters, account)
	return nil
}

func loginAttemptKey(account string) string {
	return "loginFailure:v1:" + account
}
