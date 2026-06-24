//go:build integration

package fasteth

import (
	"context"
	"testing"
	"time"

	"github.com/cryptoddev/fastabi"
)

const testRPCURL = "http://node:8545"
const testWSURL  = "ws://node:8546"

func TestAggregate3_RealNode(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, _ := fastabi.ParseAddress("0x16b9a82891338f9ba80e2d6970fdda79d1eb0dae")
	call := BuildCall(pool, "factory()")

	results, err := client.Aggregate3(ctx, []Call{call}, 100)
	if err != nil {
		t.Fatalf("Aggregate3 error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	r := results[0]
	t.Logf("success=%v returnData len=%d data=%x", r.Success, len(r.ReturnData), r.ReturnData)

	if !r.Success {
		t.Fatal("call failed (success=false)")
	}
	if len(r.ReturnData) < 32 {
		t.Fatalf("returnData too short: %d bytes", len(r.ReturnData))
	}

	var factory fastabi.Address
	copy(factory[:], r.ReturnData[12:32])
	t.Logf("factory = %s", factory.Hex())

	if factory.IsZero() {
		t.Fatal("factory address is zero")
	}
}
