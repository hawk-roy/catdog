package tracker

import (
	"context"
	"strings"
	"sync"
	"time"
)

const (
	sharedAddressCooldown = 30 * time.Second
	sharedAddressLifetime = time.Hour
	maxSharedAddresses    = 4096
)

type sharedAddressCache struct {
	resolve func(context.Context, float64, float64) (string, error)
	mu      sync.Mutex
	entries map[string]*sharedAddress
}

type sharedAddress struct {
	latitude, longitude float64
	lookedUpAt          time.Time
	address             string
	done                chan struct{}
}

func (c *sharedAddressCache) address(ctx context.Context, deviceID string, position Position) string {
	now := time.Now()
	c.mu.Lock()
	entry := c.entries[deviceID]
	if entry != nil {
		age := now.Sub(entry.lookedUpAt)
		samePoint := entry.latitude == position.Latitude && entry.longitude == position.Longitude
		if samePoint && (age < sharedAddressCooldown || (entry.address != "" && age < sharedAddressLifetime)) {
			c.mu.Unlock()
			select {
			case <-entry.done:
				return entry.address
			case <-ctx.Done():
				return ""
			}
		}
		if age < sharedAddressCooldown {
			c.mu.Unlock()
			return ""
		}
	}
	if entry == nil && len(c.entries) >= maxSharedAddresses {
		for id, cached := range c.entries {
			if now.Sub(cached.lookedUpAt) >= sharedAddressLifetime {
				delete(c.entries, id)
			}
		}
		if len(c.entries) >= maxSharedAddresses {
			c.mu.Unlock()
			return ""
		}
	}
	entry = &sharedAddress{
		latitude:   position.Latitude,
		longitude:  position.Longitude,
		lookedUpAt: now,
		done:       make(chan struct{}),
	}
	c.entries[deviceID] = entry
	c.mu.Unlock()

	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	address, err := c.resolve(lookupCtx, position.Latitude, position.Longitude)
	c.mu.Lock()
	if err == nil && lookupCtx.Err() == nil {
		entry.address = strings.TrimSpace(address)
	}
	close(entry.done)
	c.mu.Unlock()
	return entry.address
}
