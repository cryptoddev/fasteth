package fasteth

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
)

// NonceManager tracks the current nonce for an address.
// Uses optimistic local increment — fetches from RPC only on first use or after reset.
type NonceManager struct {
	mu      sync.Mutex
	current atomic.Uint64
	fetched atomic.Bool
}

func NewNonceManager() *NonceManager {
	return &NonceManager{}
}

func (nm *NonceManager) Next(ctx context.Context, c *Client, addr string) (uint64, error) {
	if !nm.fetched.Load() {
		nm.mu.Lock()
		if !nm.fetched.Load() {
			n, err := c.GetTransactionCount(ctx, addr, "pending")
			if err != nil {
				nm.mu.Unlock()
				return 0, fmt.Errorf("fetch nonce: %w", err)
			}
			nm.current.Store(n)
			nm.fetched.Store(true)
		}
		nm.mu.Unlock()
	}

	nonce := nm.current.Load()
	nm.current.Store(nonce + 1)
	return nonce, nil
}

// Reset forces a re-fetch from RPC on the next call.
// Call this after a transaction fails with nonce error.
func (nm *NonceManager) Reset() {
	nm.mu.Lock()
	nm.fetched.Store(false)
	nm.mu.Unlock()
}

// Sync re-fetches the nonce from RPC and updates the local counter.
// Only updates if RPC nonce is higher (doesn't go backwards).
func (nm *NonceManager) Sync(ctx context.Context, c *Client, addr string) error {
	n, err := c.GetTransactionCount(ctx, addr, "pending")
	if err != nil {
		return err
	}
	nm.mu.Lock()
	if n > nm.current.Load() || !nm.fetched.Load() {
		nm.current.Store(n)
	}
	nm.fetched.Store(true)
	nm.mu.Unlock()
	return nil
}
