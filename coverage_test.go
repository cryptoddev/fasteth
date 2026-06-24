package fasteth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsTransientError(t *testing.T) {
	tests := []struct {
		name  string
		err   error
		isTxn bool
	}{
		{"context.Canceled", context.Canceled, false},
		{"context.DeadlineExceeded", context.DeadlineExceeded, false},
		{"net.Error", &mockNetErr{timeout: true}, true},
		{"RPC -32000", &RPCError{Code: -32000}, true},
		{"RPC -32003", &RPCError{Code: -32003}, true},
		{"RPC -32005", &RPCError{Code: -32005}, true},
		{"RPC -32009", &RPCError{Code: -32009}, true},
		{"RPC permanent", &RPCError{Code: -32601}, false},
		{"timeout string", errors.New("timeout"), true},
		{"connection reset", errors.New("connection reset"), true},
		{"EOF", errors.New("EOF"), true},
		{"generic error", errors.New("some error"), false},
		{"nil error", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isTransientError(tt.err)
			assert.Equal(t, tt.isTxn, got)
		})
	}
}

type mockNetErr struct{ timeout bool }

func (m *mockNetErr) Error() string   { return "mock net error" }
func (m *mockNetErr) Timeout() bool   { return m.timeout }
func (m *mockNetErr) Temporary() bool { return true }

func TestWithMulticallMode(t *testing.T) {
	opt := WithMulticallMode(MulticallStandard)
	c := NewClient("http://localhost:8545", "")
	opt(c)
	assert.Equal(t, MulticallStandard, c.multicallMode)
}

func TestClientClose(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	err := c.Close()
	assert.NoError(t, err)
}

func TestBuildAggregateCalldataStandard(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	c.multicallMode = MulticallStandard
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	sel := Selector("symbol()")
	calls := []MCCall{{Target: addr, CallData: sel, AllowFailure: true}}
	data := c.buildAggregateCalldata(calls)
	require.NotEmpty(t, data)
	assert.Equal(t, aggregateSelector[:], data[:4])
}

func TestBuildTryAggregateCalldataStandard(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	c.multicallMode = MulticallStandard
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	sel := Selector("symbol()")
	calls := []MCCall{{Target: addr, CallData: sel, AllowFailure: true}}
	data := c.buildTryAggregateCalldata(calls)
	require.NotEmpty(t, data)
	assert.Equal(t, tryAggregateSelector[:], data[:4])
}

func TestBatchExec_MultipleBatches(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "")
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	sel := Selector("symbol()")
	calls := []MCCall{
		{Target: addr, CallData: sel, AllowFailure: true},
		{Target: addr, CallData: sel, AllowFailure: true},
		{Target: addr, CallData: sel, AllowFailure: true},
	}

	results, err := c.aggregate3(ctx, calls, 1)
	if err != nil {
		t.Logf("expected error: %v", err)
	}
	_ = results
}

func TestDecodeAggregateReturn_ShortRaw(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	results, err := c.decodeAggregateReturn([]byte{}, 1)
	require.NoError(t, err)
	assert.Len(t, results, 1)
}

func TestDecodeAggregateReturn_ShortRdOffset(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 64)
	setUint256(raw, 0, 10)
	setUint256(raw, 32, 1000)
	results, err := c.decodeAggregateReturn(raw, 1)
	require.NoError(t, err)
	assert.Len(t, results, 1)
}

func TestDecodeAggregateReturn_ZeroResults(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 96)
	setUint256(raw, 0, 10)
	setUint256(raw, 32, 64)
	raw[95] = 0
	results, err := c.decodeAggregateReturn(raw, 1)
	require.NoError(t, err)
	assert.Len(t, results, 1)
}

func TestDecodeAggregateReturn_ExactFit(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	n := 2
	dataLen := 2
	padded := ((dataLen + 31) / 32) * 32

	rdOffset := 64
	ofsTableStart := rdOffset + 32
	total := ofsTableStart + n*32 + n*(32+padded)
	raw := make([]byte, total)

	setUint256(raw, 0, 12345678)
	setUint256(raw, 32, uint64(rdOffset))
	setUint256(raw, 64, uint64(n))

	curOfs := uint64(n * 32)
	for i := 0; i < n; i++ {
		setUint256(raw, ofsTableStart+i*32, curOfs)
		elemStart := ofsTableStart + int(curOfs)
		setUint256(raw, elemStart, uint64(dataLen))
		copy(raw[elemStart+32:elemStart+32+dataLen], []byte{byte(i*10 + 1), byte(i*10 + 2)})
		curOfs += 32 + uint64(padded)
	}

	results, err := c.decodeAggregateReturn(raw, n)
	require.NoError(t, err)
	require.Len(t, results, n)
	assert.True(t, results[0].Success)
	assert.Equal(t, []byte{0x01, 0x02}, results[0].ReturnData)
	assert.True(t, results[1].Success)
	assert.Equal(t, []byte{0x0b, 0x0c}, results[1].ReturnData)
}

func TestDecodeAggregateReturn_TruncatedPadding(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 128)
	setUint256(raw, 0, 10)
	setUint256(raw, 32, 64)
	setUint256(raw, 64, 3)
	setUint256(raw, 96, 0)
	raw[127] = 4
	results, err := c.decodeAggregateReturn(raw, 5)
	require.NoError(t, err)
	assert.Len(t, results, 5)
	assert.False(t, results[1].Success)
}

func TestDecodeAggregateReturn_EmptyDataLen(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 160)
	setUint256(raw, 0, 10)
	setUint256(raw, 32, 64)
	setUint256(raw, 64, 2)
	setUint256(raw, 96, 0)
	setUint256(raw, 128, 64)
	raw[159] = 0
	results, err := c.decodeAggregateReturn(raw, 2)
	require.NoError(t, err)
	require.Len(t, results, 2)
}

func TestDecodeTryAggregateReturn_ShortRaw(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	results := c.decodeTryAggregateReturn([]byte{})
	assert.Empty(t, results)
}

func TestDecodeTryAggregateReturn_ShortRdOffset(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 64)
	setUint256(raw, 0, 1000)
	results := c.decodeTryAggregateReturn(raw)
	assert.Empty(t, results)
}

func TestDecodeTryAggregateReturn_ZeroResults(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 64)
	setUint256(raw, 0, 32)
	setUint256(raw, 32, 0)
	results := c.decodeTryAggregateReturn(raw)
	assert.Empty(t, results)
}

func TestDecodeTryAggregateReturn_ExactFit(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	n := 2

	rdOffset := 32
	ofsTableStart := rdOffset + 32
	elemBody := 128
	total := ofsTableStart + n*32 + n*elemBody
	raw := make([]byte, total)

	setUint256(raw, 0, uint64(rdOffset))
	setUint256(raw, 32, uint64(n))

	curOfs := uint64(n * 32)
	for i := 0; i < n; i++ {
		setUint256(raw, ofsTableStart+i*32, curOfs)
		elemStart := ofsTableStart + int(curOfs)

		if i == 0 {
			raw[elemStart+31] = 1
		}

		setUint256(raw, elemStart+32, 64)
		bytesStart := elemStart + 64

		if i == 0 {
			setUint256(raw, bytesStart, 2)
			copy(raw[bytesStart+32:bytesStart+34], []byte{0x01, 0x02})
		} else {
			setUint256(raw, bytesStart, 0)
		}

		curOfs += uint64(elemBody)
	}

	results := c.decodeTryAggregateReturn(raw)
	require.Len(t, results, n)
	assert.True(t, results[0].Success)
	assert.Equal(t, []byte{0x01, 0x02}, results[0].ReturnData)
	assert.False(t, results[1].Success)
	assert.Nil(t, results[1].ReturnData)
}

func TestDecodeTryAggregateReturn_TruncatedElem(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 128)
	setUint256(raw, 0, 32)
	setUint256(raw, 32, 1)
	setUint256(raw, 64, 0)
	setUint256(raw, 96, 32)
	raw[127] = 1
	results := c.decodeTryAggregateReturn(raw)
	require.Len(t, results, 1)
	assert.False(t, results[0].Success)
	assert.Nil(t, results[0].ReturnData)
}

func TestDecodeTryAggregateReturn_TruncatedDataAfterBytesOfs(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 128)
	setUint256(raw, 0, 32)
	setUint256(raw, 32, 1)
	setUint256(raw, 64, 0)
	setUint256(raw, 96, 32)
	results := c.decodeTryAggregateReturn(raw)
	require.Len(t, results, 1)
	assert.False(t, results[0].Success)
	assert.Empty(t, results[0].ReturnData)
}

type rpcHandler func(req jsonRpcReq) (any, *RPCError)

type jsonRpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	ID      int             `json:"id"`
}

type jsonRpcResp struct {
	JSONRPC string      `json:"jsonrpc"`
	Result  any         `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
	ID      int         `json:"id"`
}

func newMockRPCServer(handler rpcHandler) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req jsonRpcReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		result, rpcErr := handler(req)
		resp := jsonRpcResp{
			JSONRPC: "2.0",
			Result:  result,
			Error:   rpcErr,
			ID:      req.ID,
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
}

func TestRPCWithRetry_ImmediateSuccess(t *testing.T) {
	srv := newMockRPCServer(func(req jsonRpcReq) (any, *RPCError) {
		return "0x100", nil
	})
	defer srv.Close()

	c := NewClient(srv.URL, "")
	ctx := context.Background()
	result, err := RPCWithRetry[string](ctx, c, "eth_blockNumber")
	require.NoError(t, err)
	assert.Equal(t, "0x100", result)
}

func TestRPCWithRetry_ContextCanceled(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := RPCWithRetry[string](ctx, c, "eth_blockNumber")
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestRPCWithRetry_PermanentError(t *testing.T) {
	srv := newMockRPCServer(func(req jsonRpcReq) (any, *RPCError) {
		return nil, &RPCError{Code: -32601, Message: "method not found"}
	})
	defer srv.Close()

	c := NewClient(srv.URL, "")
	ctx := context.Background()
	_, err := RPCWithRetry[string](ctx, c, "eth_blockNumber")
	require.Error(t, err)
	var rpcErr *RPCError
	assert.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, -32601, rpcErr.Code)
}

func TestRPCWithRetry_TransientThenSuccess(t *testing.T) {
	attempts := 0
	srv := newMockRPCServer(func(req jsonRpcReq) (any, *RPCError) {
		attempts++
		if attempts <= 1 {
			return nil, &RPCError{Code: -32000, Message: "server error"}
		}
		return "0x100", nil
	})
	defer srv.Close()

	c := NewClient(srv.URL, "")
	ctx := context.Background()
	result, err := RPCWithRetry[string](ctx, c, "eth_blockNumber")
	require.NoError(t, err)
	assert.Equal(t, "0x100", result)
	assert.Equal(t, 2, attempts)
}

func TestRPCWithRetry_AllRetriesFail(t *testing.T) {
	srv := newMockRPCServer(func(req jsonRpcReq) (any, *RPCError) {
		return nil, &RPCError{Code: -32000, Message: "server error"}
	})
	defer srv.Close()

	c := NewClient(srv.URL, "")
	ctx := context.Background()
	_, err := RPCWithRetry[string](ctx, c, "eth_blockNumber")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "RPC failed after 3 attempts")
}

func TestAggregate3_DefaultBatch(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	sel := Selector("symbol()")
	calls := []MCCall{{Target: addr, CallData: sel, AllowFailure: true}}

	results, err := c.aggregate3(ctx, calls, 0)
	if err != nil {
		t.Logf("expected error: %v", err)
	}
	_ = results
}

func TestTryAggregate_DefaultBatch(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	sel := Selector("symbol()")
	calls := []MCCall{{Target: addr, CallData: sel, AllowFailure: true}}

	results, err := c.tryAggregate(ctx, calls, 0)
	if err != nil {
		t.Logf("expected error: %v", err)
	}
	_ = results
}

func TestDecodeResults_DecodeError(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	results := c.decodeResults([]Result{
		{Success: true, ReturnData: []byte{0x01, 0x02}},
	}, []Call{
		{OutputTypes: []fastabi.ParamType{fastabi.TUint256()}},
	})
	require.Len(t, results, 1)
	assert.True(t, results[0].Success)
	assert.Nil(t, results[0].Decoded)
}

func TestDecodeAggregateReturn_CapMaxPossible(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 128)
	setUint256(raw, 0, 10)
	setUint256(raw, 32, 64)
	setUint256(raw, 64, 100)
	setUint256(raw, 96, 0)
	results, err := c.decodeAggregateReturn(raw, 1)
	require.NoError(t, err)
	assert.Len(t, results, 1)
}

func TestDecodeAggregateReturn_CapExpectedLen(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	raw := make([]byte, 256)
	setUint256(raw, 0, 10)
	setUint256(raw, 32, 64)
	setUint256(raw, 64, 5)
	results, err := c.decodeAggregateReturn(raw, 2)
	require.NoError(t, err)
	assert.Len(t, results, 2)
}

func TestDecodeTryAggregateReturn_DataPosTruncated(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	n := 1
	elemBody := 128
	total := 32 + 32 + n*32 + n*elemBody
	raw := make([]byte, total)

	setUint256(raw, 0, 32)
	setUint256(raw, 32, uint64(n))
	setUint256(raw, 64, uint64(n*32))
	raw[127] = 1
	setUint256(raw, 128, 64)
	setUint256(raw, 160, 2)
	raw[192] = 0x01
	raw[193] = 0x02

	results := c.decodeTryAggregateReturn(raw)
	require.Len(t, results, 1)
	assert.True(t, results[0].Success)
	assert.Equal(t, []byte{0x01, 0x02}, results[0].ReturnData)
}

func TestDecodeTryAggregateReturn_DataLenTruncated(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	n := 1
	elemBody := 128
	total := 32 + 32 + n*32 + n*elemBody
	raw := make([]byte, total)

	setUint256(raw, 0, 32)
	setUint256(raw, 32, uint64(n))
	setUint256(raw, 64, uint64(n*32))
	raw[127] = 1
	setUint256(raw, 128, 64)
	setUint256(raw, 160, 100)

	results := c.decodeTryAggregateReturn(raw)
	require.Len(t, results, 1)
	assert.True(t, results[0].Success)
}

func TestEncodeRLP_Default(t *testing.T) {
	result := encodeRLP(42)
	require.NotNil(t, result)
}
