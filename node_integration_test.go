//go:build integration

package fasteth

import (
	"context"
	"testing"
	"time"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubscribe_ConnectAndClose(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ch, err := client.SubscribeNewHeads(ctx)
	if err != nil {
		t.Skipf("WS subscribe error: %v", err)
	}

	select {
	case header, ok := <-ch:
		if ok {
			t.Logf("received header: number=%s hash=%x", header.Number, header.Hash)
		}
	case <-time.After(3 * time.Second):
		t.Log("no header received within timeout")
	}
}

func TestClose_WithRealWS(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := client.SubscribeNewHeads(ctx)
	if err != nil {
		t.Skipf("WS subscribe error: %v", err)
	}

	err = client.Close()
	assert.NoError(t, err)
}

func TestNonceSync_RealRPC(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	defer client.Close()

	nm := NewNonceManager()
	ctx := context.Background()
	addr := "0x0000000000000000000000000000000000000000"

	nonce, err := nm.Next(ctx, client, addr)
	if err != nil {
		t.Logf("nonce fetch error: %v", err)
		return
	}
	t.Logf("nonce for zero address: %d", nonce)

	nm.Reset()
	err = nm.Sync(ctx, client, addr)
	if err != nil {
		t.Logf("sync error: %v", err)
	}
}

func TestAggregate3Standard_RealNode(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	client.multicallMode = MulticallStandard
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, _ := fastabi.ParseAddress("0x16b9a82891338f9ba80e2d6970fdda79d1eb0dae")
	sel := Selector("factory()")
	calls := []MCCall{
		{Target: pool, CallData: sel, AllowFailure: true},
	}

	results, err := client.aggregate3(ctx, calls, 100)
	if err != nil {
		t.Skipf("standard aggregate3 failed: %v", err)
	}
	require.Len(t, results, 1)
	assert.True(t, results[0].Success)
}

func TestBlockNumber_RealNode(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	defer client.Close()

	ctx := context.Background()
	bn, err := client.BlockNumber(ctx)
	require.NoError(t, err)
	t.Logf("block number: %d", bn)
	assert.Greater(t, bn, uint64(0))
}

func TestChainID_RealNode(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	defer client.Close()

	ctx := context.Background()
	chainID, err := client.ChainID(ctx)
	require.NoError(t, err)
	t.Logf("chain ID: %d", chainID)
	assert.Greater(t, chainID, uint64(0))
}

func TestGasPrice_RealNode(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	defer client.Close()

	ctx := context.Background()
	gp, err := client.GasPrice(ctx)
	require.NoError(t, err)
	t.Logf("gas price: %d", gp)
	assert.Greater(t, gp, uint64(0))
}

func TestGetTransactionCount_RealNode(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	defer client.Close()

	ctx := context.Background()
	count, err := client.GetTransactionCount(ctx, "0x0000000000000000000000000000000000000000", "latest")
	require.NoError(t, err)
	t.Logf("tx count: %d", count)
}
