package fasteth

import (
	"context"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockServer struct {
	handler func(req *rpcReq) *rpcResp
	server  *http.Server
	url     string
}

func newMockServer(handler func(req *rpcReq) *rpcResp) *mockServer {
	m := &mockServer{handler: handler}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		var req rpcReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		resp := m.handler(&req)
		if resp == nil {
			resp = &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x0"`)}
		}
		body, _ := json.Marshal(resp)
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	})
	m.server = &http.Server{Addr: "127.0.0.1:0", Handler: mux}

	ln, _ := net.Listen("tcp", m.server.Addr)
	m.url = "http://" + ln.Addr().String()
	go m.server.Serve(ln)
	time.Sleep(10 * time.Millisecond)
	return m
}

func (m *mockServer) Stop() {
	m.server.Close()
}

func TestCall_Success(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		assert.Equal(t, "eth_blockNumber", req.Method)
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x1234"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	result, err := RPC[string](context.Background(), c, "eth_blockNumber")
	require.NoError(t, err)
	assert.Equal(t, "0x1234", result)
}

func TestCall_RPCError(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32000, Message: "internal error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := RPC[string](context.Background(), c, "eth_blockNumber")
	require.Error(t, err)

	rpcErr, ok := err.(*RPCError)
	require.True(t, ok)
	assert.Equal(t, -32000, rpcErr.Code)
	assert.Equal(t, "internal error", rpcErr.Message)
}

func TestCall_HTTPFailure(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "")
	_, err := RPC[string](context.Background(), c, "eth_blockNumber")
	require.Error(t, err)
}

func TestCallRaw_Success(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x1a2b3c"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	raw, err := CallRaw(context.Background(), c, "eth_chainId")
	require.NoError(t, err)
	assert.Equal(t, []byte(`"0x1a2b3c"`), raw)
}

func TestBlockNumber(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		assert.Equal(t, "eth_blockNumber", req.Method)
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0xabc"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	n, err := c.BlockNumber(context.Background())
	require.NoError(t, err)
	assert.Equal(t, uint64(0xabc), n)
}

func TestChainID(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x38"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	chainID, err := c.ChainID(context.Background())
	require.NoError(t, err)
	assert.Equal(t, uint64(56), chainID)
}

func TestGasPrice(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x12a05f200"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	gp, err := c.GasPrice(context.Background())
	require.NoError(t, err)
	assert.Equal(t, uint64(5_000_000_000), gp)
}

func TestEstimateGas(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x5208"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	gas, err := c.EstimateGas(context.Background(), &CallMsg{To: "0x1234"})
	require.NoError(t, err)
	assert.Equal(t, uint64(21000), gas)
}

func TestSendRawTransaction(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		assert.Len(t, req.Params, 1)
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0xtxhash"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	hash, err := c.SendRawTransaction(context.Background(), "0xdeadbeef")
	require.NoError(t, err)
	assert.Equal(t, "0xtxhash", hash)
}

func TestGetTransactionCount(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x5"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	nonce, err := c.GetTransactionCount(context.Background(), "0xaddr", "pending")
	require.NoError(t, err)
	assert.Equal(t, uint64(5), nonce)
}

func TestBlockByNumber(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		result := `{"number":"0x1","hash":"0xabc","parentHash":"0xdef","timestamp":"0x0","transactions":[],"gasUsed":"0x0","gasLimit":"0x0"}`
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(result)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	block, err := c.BlockByNumber(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, "0x1", block.Number)
	assert.Equal(t, "0xabc", block.Hash)
}

func TestBlockByHash(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		result := `{"number":"0x1","hash":"0xabc","parentHash":"0xdef","timestamp":"0x0","transactions":[],"gasUsed":"0x0","gasLimit":"0x0"}`
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(result)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	block, err := c.BlockByHash(context.Background(), "0xabc")
	require.NoError(t, err)
	assert.Equal(t, "0xabc", block.Hash)
}

func TestTransactionReceipt(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		result := `{"transactionHash":"0xabc","status":"0x1","gasUsed":"0x5208"}`
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(result)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	receipt, err := c.TransactionReceipt(context.Background(), "0xabc")
	require.NoError(t, err)
	assert.Equal(t, "0xabc", receipt.TransactionHash)
}

func TestCallContract(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x000000000000000000000000000000000000000000000000000000000000002a"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	result, err := c.CallContract(context.Background(), &CallMsg{To: "0x1234"}, 0)
	require.NoError(t, err)
	assert.Equal(t, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x2a}, result)
}

func TestGetLogs(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		result := `[{"address":"0x1234","topics":["0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"],"data":"0x","blockNumber":"0x1"}]`
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(result)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	logs, err := c.GetLogs(context.Background(), &FilterQuery{FromBlock: "0x1", ToBlock: "0x2"})
	require.NoError(t, err)
	assert.Len(t, logs, 1)
	assert.Equal(t, "0x1234", logs[0].Address)
}

func TestStats(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x0"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	RPC[string](context.Background(), c, "eth_blockNumber")
	reqs, errs := c.Stats()
	assert.Equal(t, uint64(1), reqs)
	assert.Equal(t, uint64(0), errs)
}

func TestClose(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	err := c.Close()
	assert.NoError(t, err)
}

func TestRPCError_Error(t *testing.T) {
	e := &RPCError{Code: -32000, Message: "test error"}
	assert.Equal(t, "RPC error -32000: test error", e.Error())
}

func TestParseHexUint64_Overflow(t *testing.T) {
	result, err := fastabi.ParseHexUint64("0x1ffffffffffffffff")
	assert.NoError(t, err)
	_ = result
}

func TestBlockNumber_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "internal error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.BlockNumber(context.Background())
	require.Error(t, err)
}

func TestChainID_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.ChainID(context.Background())
	require.Error(t, err)
}

func TestGasPrice_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.GasPrice(context.Background())
	require.Error(t, err)
}

func TestEstimateGas_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.EstimateGas(context.Background(), &CallMsg{To: "0x1234"})
	require.Error(t, err)
}

func TestSendRawTransaction_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.SendRawTransaction(context.Background(), "0xdead")
	require.Error(t, err)
}

func TestGetTransactionCount_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.GetTransactionCount(context.Background(), "0xaddr", "latest")
	require.Error(t, err)
}

func TestBlockByNumber_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.BlockByNumber(context.Background(), 1)
	require.Error(t, err)
}

func TestBlockByHash_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.BlockByHash(context.Background(), "0xabc")
	require.Error(t, err)
}

func TestTransactionReceipt_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.TransactionReceipt(context.Background(), "0xabc")
	require.Error(t, err)
}

func TestCallContract_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.CallContract(context.Background(), &CallMsg{To: "0x1234"}, 12345)
	require.Error(t, err)
}

func TestCallContract_WithBlockNumber(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x00"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	result, err := c.CallContract(context.Background(), &CallMsg{To: "0x1234"}, 12345)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x00}, result)
}

func TestGetLogs_Error(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := c.GetLogs(context.Background(), &FilterQuery{})
	require.Error(t, err)
}

func TestCall_Generic(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x0"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	result, err := RPC[string](context.Background(), c, "eth_blockNumber")
	require.NoError(t, err)
	assert.Equal(t, "0x0", result)
}

func TestStats_ErrorCount(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "")
	RPC[string](context.Background(), c, "eth_blockNumber")
	reqs, errs := c.Stats()
	assert.Equal(t, uint64(1), reqs)
	assert.Equal(t, uint64(1), errs)
}

func TestSplitJSONMessages(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected int
	}{
		{
			name:     "single message",
			input:    `{"jsonrpc":"2.0","id":1}`,
			expected: 1,
		},
		{
			name:     "two messages",
			input:    `{"jsonrpc":"2.0","id":1}{"jsonrpc":"2.0","id":2}`,
			expected: 2,
		},
		{
			name:     "two messages with newline",
			input:    `{"jsonrpc":"2.0","id":1}` + "\n" + `{"jsonrpc":"2.0","id":2}`,
			expected: 2,
		},
		{
			name:     "empty input",
			input:    ``,
			expected: 0,
		},
		{
			name:     "nested object",
			input:    `{"result":{"a":1}}`,
			expected: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := splitJSONMessages([]byte(tt.input))
			assert.Len(t, results, tt.expected)
		})
	}
}

func TestParseHexByte_Invalid(t *testing.T) {
	_, err := fastabi.ParseHexByte('g', '0')
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid hex")

	_, err = fastabi.ParseHexByte('0', 'g')
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid hex")
}

func TestParseHexByte_Uppercase(t *testing.T) {
	b, err := fastabi.ParseHexByte('A', 'F')
	require.NoError(t, err)
	assert.Equal(t, byte(0xAF), b)
}

func TestHexToBytes_Invalid(t *testing.T) {
	_, err := fastabi.HexToBytes("0xGG")
	require.Error(t, err)
}

func TestParseHexUint64_Empty(t *testing.T) {
	result, err := fastabi.ParseHexUint64("")
	require.NoError(t, err)
	assert.Equal(t, uint64(0), result)
}

func TestParseHexUint64_NoPrefix(t *testing.T) {
	result, err := fastabi.ParseHexUint64("abc")
	require.NoError(t, err)
	assert.Equal(t, uint64(0xabc), result)
}

func TestParseUint256_InvalidHex(t *testing.T) {
	_, err := fastabi.NewU256FromHex("0xGG")
	require.Error(t, err)
}

func TestCall_RPCErrorWithData(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32000, Message: "revert", Data: "0x08c379a0"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := RPC[string](context.Background(), c, "eth_call")
	require.Error(t, err)
	rpcErr, ok := err.(*RPCError)
	require.True(t, ok)
	assert.Equal(t, -32000, rpcErr.Code)
	assert.Equal(t, "revert", rpcErr.Message)
	assert.Equal(t, "0x08c379a0", rpcErr.Data)
}

func TestClose_WithActiveWS(t *testing.T) {
	c := NewClient("http://localhost:8545", "ws://localhost:8546")
	c.wsActive.Store(true)
	err := c.Close()
	assert.NoError(t, err)
	assert.True(t, c.wsActive.Load())
}

func TestCall_UnmarshalError(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`{"not":"a-string"}`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := RPC[string](context.Background(), c, "eth_blockNumber")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal")
}

func TestCallRaw_RPCError(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		return &rpcResp{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32603, Message: "error"},
		}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "")
	_, err := CallRaw(context.Background(), c, "eth_blockNumber")
	require.Error(t, err)
	_, ok := err.(*RPCError)
	assert.True(t, ok)
}

func TestCallRaw_HTTPFailure(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "")
	_, err := CallRaw(context.Background(), c, "eth_blockNumber")
	require.Error(t, err)
}

func TestParseHexUint64_Uppercase(t *testing.T) {
	result, err := fastabi.ParseHexUint64("0xABC")
	require.NoError(t, err)
	assert.Equal(t, uint64(0xabc), result)
}

func TestParseHexUint64_MixedCase(t *testing.T) {
	result, err := fastabi.ParseHexUint64("0xAbC")
	require.NoError(t, err)
	assert.Equal(t, uint64(0xabc), result)
}

func TestNewClient_WithWallet(t *testing.T) {
	wallet, err := NewWalletFromPrivateKey("0x0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	c := NewClient("http://localhost:8545", "", WithWallet(wallet))
	assert.NotNil(t, c.Wallet)
	assert.Equal(t, wallet.Address, c.Wallet.Address)
}

func TestNewClient_WithNonceManager(t *testing.T) {
	nm := NewNonceManager()
	c := NewClient("http://localhost:8545", "", WithNonceManager(nm))
	assert.NotNil(t, c.Nonce)
}

func TestNewClient_WithGasCalculator(t *testing.T) {
	gc := NewGasCalculator(1.1)
	c := NewClient("http://localhost:8545", "", WithGasCalculator(gc))
	assert.NotNil(t, c.Gas)
}

func TestNewClient_WithMaxConns(t *testing.T) {
	c := NewClient("http://localhost:8545", "", WithMaxConns(200))
	assert.Equal(t, 200, c.maxConns)
}

func TestNewClient_WithMulticallAddress(t *testing.T) {
	c := NewClient("http://localhost:8545", "", WithMulticallAddress("0x0000000000000000000000000000000000000002"))
	expected, _ := fastabi.ParseAddress("0x0000000000000000000000000000000000000002")
	assert.Equal(t, expected, c.multicallAddr)
}

func TestNewClient_WithPrivateKey(t *testing.T) {
	c := NewClient("http://localhost:8545", "", WithPrivateKey("0x0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"))
	require.NotNil(t, c.Wallet)
	assert.False(t, c.Wallet.Address.IsZero())
}

func TestNewClient_WithGasMultiplier(t *testing.T) {
	c := NewClient("http://localhost:8545", "", WithGasMultiplier(2.0))
	require.NotNil(t, c.Gas)
	price := c.Gas.GetCurrentPrice()
	assert.Greater(t, price, uint64(0))
}

func TestNewClient_AllOptions(t *testing.T) {
	c := NewClient("http://localhost:8545", "ws://localhost:8546",
		WithMaxConns(50),
		WithPrivateKey("0x0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
		WithNonceManager(NewNonceManager()),
		WithGasMultiplier(1.5),
	)
	assert.Equal(t, 50, c.maxConns)
	require.NotNil(t, c.Wallet)
	require.NotNil(t, c.Nonce)
	require.NotNil(t, c.Gas)
	assert.Equal(t, "ws://localhost:8546", c.wsURL)
}

func TestClient_SignTransaction_NilWallet(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	_, err := c.SignTransaction(&LegacyTx{Nonce: 0})
	assert.EqualError(t, err, "wallet not configured")
}

func TestClient_GetNextNonce_NilNonce(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	c.Wallet, _ = NewWalletFromPrivateKey("0x0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	_, err := c.GetNextNonce(context.Background())
	assert.EqualError(t, err, "nonce manager not configured")
}

func TestClient_GetNextNonce_NilWallet(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	c.Nonce = NewNonceManager()
	_, err := c.GetNextNonce(context.Background())
	assert.EqualError(t, err, "wallet not configured")
}

func TestClient_GetGasPrice_NilGas(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	assert.Equal(t, uint64(0), c.GetGasPrice())
}

func TestClient_GetGasPrice_WithGas(t *testing.T) {
	c := NewClient("http://localhost:8545", "", WithGasMultiplier(1.0))
	price := c.GetGasPrice()
	assert.Greater(t, price, uint64(0))
}

func TestClient_SignTransaction_Success(t *testing.T) {
	c := NewClient("http://localhost:8545", "",
		WithPrivateKey("0x0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
	)
	tx := &LegacyTx{
		Nonce:    0,
		GasPrice: big.NewInt(5e9),
		Gas:      21000,
		To:       &[20]byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x11, 0x12, 0x13, 0x14},
		Value:    big.NewInt(0),
		Data:     []byte{},
		ChainID:  56,
	}
	sig, err := c.SignTransaction(tx)
	require.NoError(t, err)
	assert.Len(t, sig, 65)
	assert.GreaterOrEqual(t, sig[64], byte(147))
	assert.LessOrEqual(t, sig[64], byte(148))
}

func TestClient_GetNextNonce_FetchesFromRPC(t *testing.T) {
	ms := newMockServer(func(req *rpcReq) *rpcResp {
		assert.Equal(t, "eth_getTransactionCount", req.Method)
		return &rpcResp{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(`"0x7"`)}
	})
	defer ms.Stop()

	c := NewClient(ms.url, "",
		WithPrivateKey("0x0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
		WithNonceManager(NewNonceManager()),
	)
	nonce, err := c.GetNextNonce(context.Background())
	require.NoError(t, err)
	assert.Equal(t, uint64(7), nonce)

	nonce2, err := c.GetNextNonce(context.Background())
	require.NoError(t, err)
	assert.Equal(t, uint64(8), nonce2)
}

func TestClient_GetNextNonce_RPCError(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "",
		WithPrivateKey("0x0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
		WithNonceManager(NewNonceManager()),
	)
	_, err := c.GetNextNonce(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fetch nonce")
}
