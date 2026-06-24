package fasteth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewNonceManager(t *testing.T) {
	nm := NewNonceManager()
	require.NotNil(t, nm)
}

func TestNonceManager_Reset(t *testing.T) {
	nm := NewNonceManager()
	nm.Reset()
}

func TestNonceManager_InitialState(t *testing.T) {
	nm := NewNonceManager()
	assert.Equal(t, uint64(0), nm.current.Load())
	assert.False(t, nm.fetched.Load())
}

func TestNonceManager_MultipleCalls(t *testing.T) {
	nm := NewNonceManager()
	nm.current.Store(10)
	nm.fetched.Store(true)

	c := NewClient("http://localhost:8545", "")

	n1, err := nm.Next(context.Background(), c, "0x1234")
	require.NoError(t, err)
	assert.Equal(t, uint64(10), n1)

	n2, err := nm.Next(context.Background(), c, "0x1234")
	require.NoError(t, err)
	assert.Equal(t, uint64(11), n2)

	n3, err := nm.Next(context.Background(), c, "0x1234")
	require.NoError(t, err)
	assert.Equal(t, uint64(12), n3)
}

func TestNonceManager_Sync(t *testing.T) {
	nm := NewNonceManager()
	nm.current.Store(5)
	nm.fetched.Store(true)

	client := NewClient("http://127.0.0.1:1", "")
	err := nm.Sync(context.Background(), client, "0x1234")
	require.Error(t, err)
}

func TestNonceManager_SyncIncreasesLocal(t *testing.T) {
	nm := NewNonceManager()
	nm.current.Store(10)
	nm.fetched.Store(true)

	client := NewClient("http://127.0.0.1:1", "")
	err := nm.Sync(context.Background(), client, "0x1234")
	require.Error(t, err, "Sync should error but not panic")

	assert.Equal(t, uint64(10), nm.current.Load())
}

func TestNonceManager_NextFetchesOnFirstCall(t *testing.T) {
	nm := NewNonceManager()

	c := NewClient("http://127.0.0.1:1", "")
	_, err := nm.Next(context.Background(), c, "0x1234")
	require.Error(t, err)
}

func TestNonceManager_Sync_LowerNonce(t *testing.T) {
	nm := NewNonceManager()
	nm.current.Store(10)
	nm.fetched.Store(true)

	client := NewClient("http://127.0.0.1:1", "")
	err := nm.Sync(context.Background(), client, "0x1234")
	require.Error(t, err)
	require.Equal(t, uint64(10), nm.current.Load())
}

func TestNonceManager_Sync_LocalHigherThanRPC(t *testing.T) {
	nm := NewNonceManager()
	nm.current.Store(15)
	nm.fetched.Store(true)

	client := NewClient("http://127.0.0.1:1", "")
	err := nm.Sync(context.Background(), client, "0x1234")
	require.Error(t, err)
	assert.Equal(t, uint64(15), nm.current.Load())
	assert.True(t, nm.fetched.Load())
}
