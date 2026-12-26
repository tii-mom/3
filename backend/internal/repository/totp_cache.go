package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const (
	totpSetupKeyPrefix    = "totp:setup:"
	totpLoginKeyPrefix    = "totp:login:"
	totpAttemptsKeyPrefix = "totp:attempts:"
	totpStepUpKeyPrefix   = "totp:stepup:"
	totpAttemptsTTL       = 15 * time.Minute
)

// TotpCache implements service.TotpCache using Redis
type TotpCache struct {
	rdb *redis.Client
}

// This guard is for a single Redis primary with no eviction. A missing epoch
// means replay history may have vanished. Refuse proofs and new sessions for
// longer than the 3 accepted 30s steps, using the same clock for all replicas.
// Never release a session belonging to an earlier epoch.
const totpEpochKey = "totp:replay-epoch:v1"
const totpGuard = `
local now = tonumber(redis.call("TIME")[1])
local epoch = redis.call("GET", KEYS[1])
if not epoch then
  redis.call("SET", KEYS[1], tostring(now))
  return redis.error_reply("TOTP replay history unavailable")
end
if not string.match(epoch, "^%d+$") or tonumber(epoch) < 1 or now - tonumber(epoch) < 121 then
  return redis.error_reply("TOTP replay history unavailable")
end
local prefix = epoch .. ":"
local function current(key)
  local data = redis.call("GET", key)
  if not data or string.sub(data,1,#prefix) ~= prefix then return false end
  return string.sub(data,#prefix+1)
end
`

var warmTotpGuard = redis.NewScript(totpGuard + "return 1")
var readTotpLogin = redis.NewScript(totpGuard + "return current(KEYS[2])")
var writeTotpLogin = redis.NewScript(totpGuard + `
return redis.call("SET", KEYS[2], prefix .. ARGV[1], "PX", ARGV[2])
`)

// NewTotpCache creates a new TOTP cache
func NewTotpCache(rdb *redis.Client) service.TotpCache {
	// Start the waiting period before serving traffic. Every protected
	// operation checks again atomically, including if Redis was down at boot.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = warmTotpGuard.Run(ctx, rdb, []string{totpEpochKey}).Err()
	return &TotpCache{rdb: rdb}
}

// GetSetupSession retrieves a TOTP setup session
func (c *TotpCache) GetSetupSession(ctx context.Context, userID int64) (*service.TotpSetupSession, error) {
	key := fmt.Sprintf("%s%d", totpSetupKeyPrefix, userID)
	data, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, fmt.Errorf("get setup session: %w", err)
	}

	var session service.TotpSetupSession
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("unmarshal setup session: %w", err)
	}

	return &session, nil
}

// SetSetupSession stores a TOTP setup session
func (c *TotpCache) SetSetupSession(ctx context.Context, userID int64, session *service.TotpSetupSession, ttl time.Duration) error {
	key := fmt.Sprintf("%s%d", totpSetupKeyPrefix, userID)
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("marshal setup session: %w", err)
	}

	if err := c.rdb.Set(ctx, key, data, ttl).Err(); err != nil {
		return fmt.Errorf("set setup session: %w", err)
	}

	return nil
}

// DeleteSetupSession deletes a TOTP setup session
func (c *TotpCache) DeleteSetupSession(ctx context.Context, userID int64) error {
	key := fmt.Sprintf("%s%d", totpSetupKeyPrefix, userID)
	return c.rdb.Del(ctx, key).Err()
}

// GetLoginSession retrieves a TOTP login session
func (c *TotpCache) GetLoginSession(ctx context.Context, tempToken string) (*service.TotpLoginSession, error) {
	key := totpLoginKeyPrefix + tempToken
	data, err := readTotpLogin.Run(ctx, c.rdb, []string{totpEpochKey, key}).Text()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, fmt.Errorf("get login session: %w", err)
	}

	var session service.TotpLoginSession
	if err := json.Unmarshal([]byte(data), &session); err != nil {
		return nil, fmt.Errorf("unmarshal login session: %w", err)
	}

	return &session, nil
}

// SetLoginSession stores a TOTP login session
func (c *TotpCache) SetLoginSession(ctx context.Context, tempToken string, session *service.TotpLoginSession, ttl time.Duration) error {
	key := totpLoginKeyPrefix + tempToken
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("marshal login session: %w", err)
	}

	if err := writeTotpLogin.Run(ctx, c.rdb, []string{totpEpochKey, key}, data, ttl.Milliseconds()).Err(); err != nil {
		return fmt.Errorf("set login session: %w", err)
	}

	return nil
}

// DeleteLoginSession deletes a TOTP login session
func (c *TotpCache) DeleteLoginSession(ctx context.Context, tempToken string) error {
	key := totpLoginKeyPrefix + tempToken
	return c.rdb.Del(ctx, key).Err()
}

// Atomically reject both code replay across sessions and competing valid
// codes for one login. The marker outlives all three allowed 30s TOTP slots.
var consumeVerification = redis.NewScript(totpGuard + `
if #KEYS == 3 and not current(KEYS[3]) then return 0 end
if not redis.call("SET", KEYS[2], "1", "NX", "EX", 120) then return 0 end
if #KEYS == 3 then redis.call("DEL", KEYS[3]) end
return 1
`)

func (c *TotpCache) ConsumeVerification(ctx context.Context, userID int64, proofID, tempToken string) (bool, error) {
	keys := []string{totpEpochKey, fmt.Sprintf("totp:used:%d:%s", userID, proofID)}
	if tempToken != "" {
		keys = append(keys, totpLoginKeyPrefix+tempToken)
	}
	result, err := consumeVerification.Run(ctx, c.rdb, keys).Int()
	if err != nil {
		return false, fmt.Errorf("consume TOTP verification: %w", err)
	}
	return result == 1, nil
}

// IncrementVerifyAttempts increments the verify attempt counter
func (c *TotpCache) IncrementVerifyAttempts(ctx context.Context, userID int64) (int, error) {
	key := fmt.Sprintf("%s%d", totpAttemptsKeyPrefix, userID)

	// Use pipeline for atomic increment and set TTL
	pipe := c.rdb.Pipeline()
	incrCmd := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, totpAttemptsTTL)

	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("increment verify attempts: %w", err)
	}

	count, err := incrCmd.Result()
	if err != nil {
		return 0, fmt.Errorf("get increment result: %w", err)
	}

	return int(count), nil
}

// GetVerifyAttempts gets the current verify attempt count
func (c *TotpCache) GetVerifyAttempts(ctx context.Context, userID int64) (int, error) {
	key := fmt.Sprintf("%s%d", totpAttemptsKeyPrefix, userID)
	count, err := c.rdb.Get(ctx, key).Int()
	if err != nil {
		if err == redis.Nil {
			return 0, nil
		}
		return 0, fmt.Errorf("get verify attempts: %w", err)
	}
	return count, nil
}

// ClearVerifyAttempts clears the verify attempt counter
func (c *TotpCache) ClearVerifyAttempts(ctx context.Context, userID int64) error {
	key := fmt.Sprintf("%s%d", totpAttemptsKeyPrefix, userID)
	return c.rdb.Del(ctx, key).Err()
}

func totpStepUpKey(userID int64, sessionKey string) string {
	return fmt.Sprintf("%s%d:%s", totpStepUpKeyPrefix, userID, sessionKey)
}

// SetStepUpGrant 记录一次 step-up 验证通过（sudo 窗口），绑定用户+会话。
func (c *TotpCache) SetStepUpGrant(ctx context.Context, userID int64, sessionKey string, ttl time.Duration) error {
	return c.rdb.Set(ctx, totpStepUpKey(userID, sessionKey), "1", ttl).Err()
}

// HasStepUpGrant 检查 step-up 授权是否仍在有效期内。
func (c *TotpCache) HasStepUpGrant(ctx context.Context, userID int64, sessionKey string) (bool, error) {
	_, err := c.rdb.Get(ctx, totpStepUpKey(userID, sessionKey)).Result()
	if err != nil {
		if err == redis.Nil {
			return false, nil
		}
		return false, fmt.Errorf("get step-up grant: %w", err)
	}
	return true, nil
}
