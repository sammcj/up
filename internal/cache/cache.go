package cache

import (
	"sync"
	"time"

	"github.com/sammcj/up/internal/models"
)

// TransactionCache provides in-memory caching for transactions
type TransactionCache struct {
	mu      sync.RWMutex
	entries map[string]*cacheEntry
}

type cacheEntry struct {
	transactions []models.TransactionResource
	fetchedAt    time.Time
	until        string // The "until" date used when fetching
}

// New creates a new transaction cache
func New() *TransactionCache {
	return &TransactionCache{
		entries: make(map[string]*cacheEntry),
	}
}

// cacheKey generates a key for the cache
func cacheKey(accountID, since string) string {
	return accountID + ":" + since
}

// Get retrieves cached transactions if available and fresh
// Returns nil if cache miss or stale
func (c *TransactionCache) Get(accountID, since, until string) []models.TransactionResource {
	c.mu.RLock()
	defer c.mu.RUnlock()

	key := cacheKey(accountID, since)
	entry, ok := c.entries[key]
	if !ok {
		return nil
	}

	// Cache is valid if:
	// 1. The "until" date matches (same query range)
	// 2. OR the cached "until" is today and less than 60 minutes old
	today := time.Now().Format("2006-01-02")
	if entry.until == until {
		// Exact match - use cache
		return entry.transactions
	}
	if entry.until == today && time.Since(entry.fetchedAt) < 60*time.Minute {
		// Today's data, recently fetched - use cache
		return entry.transactions
	}

	return nil
}

// Set stores transactions in the cache
func (c *TransactionCache) Set(accountID, since, until string, transactions []models.TransactionResource) {
	c.mu.Lock()
	defer c.mu.Unlock()

	key := cacheKey(accountID, since)
	c.entries[key] = &cacheEntry{
		transactions: transactions,
		fetchedAt:    time.Now(),
		until:        until,
	}
}

// Invalidate removes a cache entry
func (c *TransactionCache) Invalidate(accountID, since string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	key := cacheKey(accountID, since)
	delete(c.entries, key)
}

// Clear removes all cache entries
func (c *TransactionCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries = make(map[string]*cacheEntry)
}
