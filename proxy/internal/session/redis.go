package session

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// Both keys share a hash tag. Redis owns time, expiration, collision marking
// and capacity eviction atomically; two Pods cannot overwrite a conflict.
const redisCacheScript = `
local clock = redis.call('TIME')
local now = tonumber(clock[1]) * 1000 + math.floor(tonumber(clock[2]) / 1000)
local ttl = tonumber(ARGV[2])
local capacity = tonumber(ARGV[3])
-- Eviction or an interrupted/OOM write can remove one half of the index.
-- Forget only this namespace's cache rather than retaining orphaned fields.
if redis.call('HLEN', KEYS[1]) ~= redis.call('ZCARD', KEYS[2]) then
  redis.call('DEL', KEYS[1], KEYS[2])
end
local expired = redis.call('ZRANGEBYSCORE', KEYS[2], '-inf', now, 'LIMIT', 0, 128)
for _, id in ipairs(expired) do redis.call('HDEL', KEYS[1], id); redis.call('ZREM', KEYS[2], id) end
local result = {'', ''}
if ARGV[1] == 'lookup' then
  for i = 4, #ARGV do
    local id = ARGV[i]
    local expires = tonumber(redis.call('ZSCORE', KEYS[2], id))
    if expires and expires > now then
      local root = redis.call('HGET', KEYS[1], id)
      if root then
        redis.call('ZADD', KEYS[2], now + ttl, id)
        result = {id, root}
        break
      end
    end
  end
else
  for i = 4, #ARGV, 3 do
    local id, root = ARGV[i], ARGV[i+1]
    local remaining = math.min(ttl, tonumber(ARGV[i+2]))
    if remaining > 0 then
      local expires = tonumber(redis.call('ZSCORE', KEYS[2], id))
      local old = nil
      if expires and expires > now then old = redis.call('HGET', KEYS[1], id) end
      if old and old ~= root then root = '!' end
      redis.call('HSET', KEYS[1], id, root)
      redis.call('ZADD', KEYS[2], math.max(expires or 0, now + remaining), id)
    end
  end
end
local excess = redis.call('ZCARD', KEYS[2]) - capacity
if excess > 0 then
  local victims = redis.call('ZRANGE', KEYS[2], 0, excess-1)
  for _, id in ipairs(victims) do redis.call('HDEL', KEYS[1], id); redis.call('ZREM', KEYS[2], id) end
end
redis.call('PEXPIRE', KEYS[1], ttl)
redis.call('PEXPIRE', KEYS[2], ttl)
return result
`

type RedisCache struct {
	client   *redis.Client
	keys     []string
	capacity int
	ttl      time.Duration
}

func NewRedisCache(rawURL, prefix string, capacity int, ttl, timeout time.Duration) (*RedisCache, error) {
	opts, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, errors.New("invalid SESSION_REDIS_URL")
	}
	if timeout <= 0 {
		timeout = DefaultCacheTimeout
	}
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}
	if capacity <= 0 {
		capacity = DefaultCacheEntries
	}
	if prefix == "" {
		prefix = "commandcode:session:v2"
	}
	opts.ContextTimeoutEnabled = true
	opts.DialTimeout, opts.ReadTimeout, opts.WriteTimeout, opts.PoolTimeout = timeout, timeout, timeout, timeout
	opts.MaxRetries, opts.PoolSize, opts.MinIdleConns = -1, 8, 0
	opts.MaxActiveConns = 8
	opts.DialerRetries = 1
	opts.Protocol, opts.DisableIdentity = 2, true
	return &RedisCache{client: redis.NewClient(opts), keys: []string{prefix + ":{sessions}:values", prefix + ":{sessions}:expires"}, capacity: capacity, ttl: ttl}, nil
}

func (c *RedisCache) Close() error                   { return c.client.Close() }
func (c *RedisCache) Ping(ctx context.Context) error { return c.client.Ping(ctx).Err() }

func (c *RedisCache) Lookup(ctx context.Context, aliases []string) (Match, error) {
	args := []any{"lookup", c.ttl.Milliseconds(), c.capacity}
	for _, alias := range aliases {
		args = append(args, alias)
	}
	result, err := c.client.Eval(ctx, redisCacheScript, c.keys, args...).StringSlice()
	if err != nil {
		return Match{}, err
	}
	if len(result) != 2 {
		return Match{}, errors.New("invalid session cache response")
	}
	return Match{Alias: result[0], Root: result[1]}, nil
}

func (c *RedisCache) Remember(ctx context.Context, aliases []string, root string) error {
	now := time.Now()
	snapshots := make([]cacheSnapshot, 0, len(aliases))
	for _, alias := range aliases {
		snapshots = append(snapshots, cacheSnapshot{Alias: alias, Root: root, Used: now})
	}
	return c.importSnapshots(ctx, snapshots)
}

func (c *RedisCache) importSnapshots(ctx context.Context, snapshots []cacheSnapshot) error {
	args := []any{"remember", c.ttl.Milliseconds(), c.capacity}
	for _, snapshot := range snapshots {
		remaining := c.ttl - time.Since(snapshot.Used)
		if remaining > 0 {
			args = append(args, snapshot.Alias, snapshot.Root, remaining.Milliseconds())
		}
	}
	if len(args) == 3 {
		return nil
	}
	return c.client.Eval(ctx, redisCacheScript, c.keys, args...).Err()
}
