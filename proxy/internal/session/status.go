package session

// Status is a constant-time, local-only view. Resident entries include lazy
// expirations and Redis mirrors; this is never the shared Redis key count.
type Status struct {
	Mode             string  `json:"mode"`
	State            string  `json:"state"`
	LocalEntries     int     `json:"localEntries"`
	Capacity         int     `json:"capacity"`
	TTLSeconds       float64 `json:"ttlSeconds"`
	RedisFailures    uint64  `json:"redisFailures"`
	RedisLastSuccess int64   `json:"redisLastSuccess"`
}

func (c *MemoryCache) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Status{Mode: "local", State: "local", LocalEntries: len(c.entries), Capacity: c.capacity, TTLSeconds: c.ttl.Seconds()}
}

func (c *SharedCache) Status() Status {
	out := c.local.Status()
	out.Mode = "redis"
	out.RedisLastSuccess = c.lastSuccess.Load()
	out.RedisFailures = c.failures.Load()
	switch {
	case !c.healthy.Load():
		out.State = "fallback"
	case out.RedisLastSuccess == 0:
		out.State = "checking"
	default:
		out.State = "connected"
	}
	return out
}

func (r *Resolver) Status() Status {
	if r.cache == nil {
		return Status{Mode: "off", State: "off"}
	}
	if c, ok := r.cache.(interface{ Status() Status }); ok {
		return c.Status()
	}
	return Status{Mode: "custom", State: "unknown"}
}
