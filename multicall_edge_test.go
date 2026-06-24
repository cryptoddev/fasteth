package fasteth

import (
	"context"
	"testing"
	"time"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeAggregateReturn_Empty(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	results, err := c.decodeAggregateReturn(nil, 5)
	require.NoError(t, err)
	assert.Len(t, results, 5)
	for _, r := range results {
		assert.False(t, r.Success)
		assert.Nil(t, r.ReturnData)
	}
}

func TestDecodeAggregateReturn_Truncated(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	results, err := c.decodeAggregateReturn([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, 3)
	require.NoError(t, err)
	assert.Len(t, results, 3)
}

func TestDecodeAggregateReturn_EmptyArray(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 96)
	raw[32] = 0x20
	c.decodeAggregateReturn(raw, 5)
}

func TestDecodeTryAggregateReturn_Empty(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	results := c.decodeTryAggregateReturn(nil)
	assert.Empty(t, results)
}

func TestDecodeTryAggregateReturn_Truncated(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	results := c.decodeTryAggregateReturn([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	assert.Empty(t, results)
}

func TestAggregate3_ContextCancelled(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	_, err := c.Aggregate3(ctx, []Call{{Target: addr, Signature: "token0()"}}, 100)
	require.Error(t, err)
}

func TestTryAggregate_ContextCancelled(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	_, err := c.TryAggregate(ctx, []Call{{Target: addr, Signature: "token0()"}}, 100)
	require.Error(t, err)
}

func TestBatchExec_ZeroCalls(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	results, err := c.aggregate3(context.Background(), nil, 100)
	require.NoError(t, err)
	assert.Nil(t, results)

	results, err = c.aggregate3(context.Background(), []MCCall{}, 100)
	require.NoError(t, err)
	assert.Nil(t, results)
}

func TestBatchExec_SingleBatch(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	sel := Selector("token0()")
	_, err := c.aggregate3(ctx, []MCCall{{Target: addr, CallData: sel, AllowFailure: true}}, 100)
	require.Error(t, err)
}

func TestTypedToRaw_WithInputs(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	arg, _ := fastabi.ParseAddress("0xabcdefabcdefabcdefabcdefabcdefabcdefabcd")

	calls := []Call{{
		Target:     addr,
		Signature:  "transfer(address,uint256)",
		InputTypes: []fastabi.ParamType{fastabi.TAddress(), fastabi.TUint256()},
		Inputs:     []any{arg, fastabi.NewU64(100)},
	}}

	raw := c.typedToRaw(calls)
	require.Len(t, raw, 1)
	assert.Equal(t, addr, raw[0].Target)
	assert.Greater(t, len(raw[0].CallData), 4)
}

func TestTypedToRaw_NoInputs(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")

	calls := []Call{{
		Target:    addr,
		Signature: "symbol()",
	}}

	raw := c.typedToRaw(calls)
	require.Len(t, raw, 1)
	assert.Len(t, raw[0].CallData, 4)
}

func TestDecodeResults_EmptyOutputTypes(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := []Result{{Success: true, ReturnData: []byte{0x01, 0x02}}}
	calls := []Call{{}}
	results := c.decodeResults(raw, calls)
	require.Len(t, results, 1)
	assert.True(t, results[0].Success)
	assert.Equal(t, []byte{0x01, 0x02}, results[0].ReturnData)
	assert.Nil(t, results[0].Decoded)
}

func TestDecodeResults_EmptyReturnData(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := []Result{{Success: true, ReturnData: nil}}
	calls := []Call{{OutputTypes: []fastabi.ParamType{fastabi.TUint256()}}}
	results := c.decodeResults(raw, calls)
	require.Len(t, results, 1)
	assert.True(t, results[0].Success)
	assert.Nil(t, results[0].ReturnData)
	assert.Nil(t, results[0].Decoded)
}

func TestBuildAggregateCalldataCustom_Empty(t *testing.T) {
	calldata := BuildAggregateCalldataCustom(nil)
	assert.NotEmpty(t, calldata)
	assert.Equal(t, aggregateSelector[:], calldata[:4])
}

func TestBuildTryAggregateCalldataCustom_Empty(t *testing.T) {
	calldata := BuildTryAggregateCalldataCustom(nil)
	assert.NotEmpty(t, calldata)
	assert.Equal(t, tryAggregateSelector[:], calldata[:4])
}
