package fasteth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cryptoddev/fastabi"
	"github.com/bytedance/sonic"
	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
	"github.com/valyala/fasthttp"
)

const (
	defaultTimeout     = 10 * time.Second
	defaultMaxConns    = 100
	defaultMulticall   = "0xcA11bde05977b3631167028862bE2a173976CA11"

	maxRPCRetries      = 3
	baseRetryBackoff   = 100 * time.Millisecond
	maxRetryBackoff    = 10 * time.Second
)

type Client struct {
	rpcURL     string
	wsURL      string
	httpClient *fasthttp.Client

	maxConns        int
	multicallAddr   fastabi.Address
	multicallMode   MulticallMode

	wsConn   net.Conn
	wsMu     sync.Mutex
	wsActive atomic.Bool

	reqPool  sync.Pool
	respPool sync.Pool

	reqID atomic.Uint64

	subsMu sync.RWMutex
	subs   map[string]func()

	reqCount atomic.Uint64
	errCount atomic.Uint64

	Wallet *Wallet
	Nonce  *NonceManager
	Gas    *GasCalculator
	Oracle *PriceOracle
}

type ClientOption func(*Client)

func WithMaxConns(n int) ClientOption {
	return func(c *Client) { c.maxConns = n }
}

func WithMulticallAddress(addr string) ClientOption {
	return func(c *Client) {
		a, _ := fastabi.ParseAddress(addr)
		c.multicallAddr = a
	}
}

func WithWallet(w *Wallet) ClientOption {
	return func(c *Client) { c.Wallet = w }
}

func WithNonceManager(n *NonceManager) ClientOption {
	return func(c *Client) { c.Nonce = n }
}

func WithGasCalculator(g *GasCalculator) ClientOption {
	return func(c *Client) { c.Gas = g }
}

func WithPrivateKey(privateKeyHex string) ClientOption {
	return func(c *Client) {
		w, err := NewWalletFromPrivateKey(privateKeyHex)
		if err != nil {
			panic("fasteth: invalid private key: " + err.Error())
		}
		c.Wallet = w
	}
}

func WithGasMultiplier(multiplier float64) ClientOption {
	return func(c *Client) {
		c.Gas = NewGasCalculator(multiplier)
	}
}

func NewClient(rpcURL, wsURL string, opts ...ClientOption) *Client {
	mc, _ := fastabi.ParseAddress(defaultMulticall)
	c := &Client{
		rpcURL:        rpcURL,
		wsURL:         wsURL,
		maxConns:      defaultMaxConns,
		multicallAddr: mc,
		subs:          make(map[string]func()),
	}
	for _, opt := range opts {
		opt(c)
	}

	c.httpClient = &fasthttp.Client{
		MaxConnsPerHost:               c.maxConns,
		ReadTimeout:                   defaultTimeout,
		WriteTimeout:                  defaultTimeout,
		MaxIdleConnDuration:           60 * time.Second,
		MaxIdemponentCallAttempts:     3,
		ReadBufferSize:                4096,
		WriteBufferSize:               4096,
		DisablePathNormalizing:        true,
		DisableHeaderNamesNormalizing: true,
	}

	c.reqPool = sync.Pool{
		New: func() interface{} {
			return &rpcReq{JSONRPC: "2.0", Params: make([]any, 0, 4)}
		},
	}
	c.respPool = sync.Pool{
		New: func() interface{} { return &rpcResp{} },
	}

	return c
}

type rpcReq struct {
	JSONRPC string `json:"jsonrpc"`
	ID      uint64 `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

type rpcResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      uint64          `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("RPC error %d: %s", e.Code, e.Message)
}

func isTransientError(err error) bool {
	if err == nil {
		return false
	}
	// Context errors are not transient (they're intentional cancellations)
	if err == context.Canceled || err == context.DeadlineExceeded {
		return false
	}

	// Network errors are transient
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}

	// Check for specific transient RPC error codes
	var rpcErr *RPCError
	if errors.As(err, &rpcErr) {
		transientCodes := map[int]bool{
			-32000: true,
			-32003: true,
			-32005: true,
			-32009: true,
		}
		return transientCodes[rpcErr.Code]
	}

	errStr := strings.ToLower(err.Error())
	transientPatterns := []string{
		"timeout",
		"connection reset",
		"connection refused",
		"i/o timeout",
		"eof",
		"read: connection reset",
	}
	for _, pattern := range transientPatterns {
		if strings.Contains(errStr, pattern) {
			return true
		}
	}

	return false
}

func (c *Client) getReq() *rpcReq {
	r := c.reqPool.Get().(*rpcReq)
	r.ID = c.reqID.Add(1)
	r.Params = r.Params[:0]
	return r
}

func (c *Client) putReq(r *rpcReq) {
	r.Params = r.Params[:0]
	c.reqPool.Put(r)
}

func (c *Client) getResp() *rpcResp {
	return c.respPool.Get().(*rpcResp)
}

func (c *Client) putResp(r *rpcResp) {
	r.Result = nil
	r.Error = nil
	c.respPool.Put(r)
}

func RPC[T any](ctx context.Context, c *Client, method string, params ...any) (T, error) {
	var zero T
	c.reqCount.Add(1)

	req := c.getReq()
	defer c.putReq(req)
	req.Method = method
	req.Params = append(req.Params, params...)

	buf, err := sonic.Marshal(req)
	if err != nil {
		c.errCount.Add(1)
		return zero, fmt.Errorf("encode: %w", err)
	}

	fastReq := fasthttp.AcquireRequest()
	fastResp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseRequest(fastReq)
	defer fasthttp.ReleaseResponse(fastResp)

	fastReq.Header.SetMethod("POST")
	fastReq.Header.SetContentType("application/json")
	fastReq.Header.Set("Accept", "application/json")
	fastReq.SetRequestURI(c.rpcURL)
	fastReq.SetBody(buf)

	if err := c.httpClient.DoTimeout(fastReq, fastResp, defaultTimeout); err != nil {
		c.errCount.Add(1)
		return zero, fmt.Errorf("http: %w", err)
	}

	resp := c.getResp()
	body := fastResp.Body()

	if err := sonic.Unmarshal(body, resp); err != nil {
		c.putResp(resp)
		c.errCount.Add(1)
		return zero, fmt.Errorf("decode: %w", err)
	}

	if resp.Error != nil {
		rpcErr := resp.Error
		c.putResp(resp)
		c.errCount.Add(1)
		return zero, rpcErr
	}

	var result T
	if err := sonic.Unmarshal(resp.Result, &result); err != nil {
		c.putResp(resp)
		return zero, fmt.Errorf("unmarshal: %w", err)
	}

	c.putResp(resp)
	return result, nil
}

// RPCWithRetry executes a JSON-RPC call with automatic retry logic for transient errors.
func RPCWithRetry[T any](ctx context.Context, c *Client, method string, params ...any) (T, error) {
	var zero T
	var lastErr error

	for attempt := 0; attempt < maxRPCRetries; attempt++ {
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		default:
		}

		result, err := RPC[T](ctx, c, method, params...)
		if err == nil {
			return result, nil
		}

		lastErr = err

		if !isTransientError(err) {
			return zero, err
		}

		if attempt < maxRPCRetries-1 {
			backoff := baseRetryBackoff * time.Duration(1<<uint(attempt))
			if backoff > maxRetryBackoff {
				backoff = maxRetryBackoff
			}

			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return zero, ctx.Err()
			}
		}
	}

	return zero, fmt.Errorf("RPC failed after %d attempts: %w", maxRPCRetries, lastErr)
}

func CallRaw(ctx context.Context, c *Client, method string, params ...any) ([]byte, error) {
	c.reqCount.Add(1)

	req := c.getReq()
	defer c.putReq(req)
	req.Method = method
	req.Params = append(req.Params, params...)

	buf, err := sonic.Marshal(req)
	if err != nil {
		c.errCount.Add(1)
		return nil, fmt.Errorf("encode: %w", err)
	}

	fastReq := fasthttp.AcquireRequest()
	fastResp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseRequest(fastReq)
	defer fasthttp.ReleaseResponse(fastResp)

	fastReq.Header.SetMethod("POST")
	fastReq.Header.SetContentType("application/json")
	fastReq.Header.Set("Accept", "application/json")
	fastReq.SetRequestURI(c.rpcURL)
	fastReq.SetBody(buf)

	if err := c.httpClient.DoTimeout(fastReq, fastResp, defaultTimeout); err != nil {
		c.errCount.Add(1)
		return nil, fmt.Errorf("http: %w", err)
	}

	resp := c.getResp()
	body := fastResp.Body()

	if err := sonic.Unmarshal(body, resp); err != nil {
		c.putResp(resp)
		c.errCount.Add(1)
		return nil, fmt.Errorf("decode: %w", err)
	}

	if resp.Error != nil {
		rpcErr := resp.Error
		c.putResp(resp)
		c.errCount.Add(1)
		return nil, rpcErr
	}

	raw := make([]byte, len(resp.Result))
	copy(raw, resp.Result)
	c.putResp(resp)
	return raw, nil
}

func (c *Client) BlockNumber(ctx context.Context) (uint64, error) {
	s, err := RPC[string](ctx, c, "eth_blockNumber")
	if err != nil {
		return 0, err
	}
	return fastabi.ParseHexUint64(s)
}

func (c *Client) GetLogs(ctx context.Context, filter *FilterQuery) ([]Log, error) {
	return RPC[[]Log](ctx, c, "eth_getLogs", filter)
}

func (c *Client) GasPrice(ctx context.Context) (uint64, error) {
	s, err := RPC[string](ctx, c, "eth_gasPrice")
	if err != nil {
		return 0, err
	}
	return fastabi.ParseHexUint64(s)
}

func (c *Client) CallContract(ctx context.Context, msg *CallMsg, blockNumber uint64) ([]byte, error) {
	block := "latest"
	if blockNumber != 0 {
		block = fmt.Sprintf("0x%x", blockNumber)
	}
	s, err := RPC[string](ctx, c, "eth_call", msg, block)
	if err != nil {
		return nil, err
	}
	return fastabi.HexToBytes(s)
}

func (c *Client) SendRawTransaction(ctx context.Context, rawTxHex string) (string, error) {
	return RPC[string](ctx, c, "eth_sendRawTransaction", rawTxHex)
}

func (c *Client) GetTransactionCount(ctx context.Context, addr string, tag string) (uint64, error) {
	s, err := RPC[string](ctx, c, "eth_getTransactionCount", addr, tag)
	if err != nil {
		return 0, err
	}
	return fastabi.ParseHexUint64(s)
}

func (c *Client) ChainID(ctx context.Context) (uint64, error) {
	s, err := RPC[string](ctx, c, "eth_chainId")
	if err != nil {
		return 0, err
	}
	return fastabi.ParseHexUint64(s)
}

func (c *Client) EstimateGas(ctx context.Context, msg *CallMsg) (uint64, error) {
	s, err := RPC[string](ctx, c, "eth_estimateGas", msg)
	if err != nil {
		return 0, err
	}
	return fastabi.ParseHexUint64(s)
}

func (c *Client) BlockByNumber(ctx context.Context, number uint64) (*Block, error) {
	return RPC[*Block](ctx, c, "eth_getBlockByNumber", fmt.Sprintf("0x%x", number), false)
}

func (c *Client) BlockByHash(ctx context.Context, hash string) (*Block, error) {
	return RPC[*Block](ctx, c, "eth_getBlockByHash", hash, false)
}

func (c *Client) TransactionReceipt(ctx context.Context, txHash string) (*Receipt, error) {
	return RPC[*Receipt](ctx, c, "eth_getTransactionReceipt", txHash)
}

func Subscribe[T any](ctx context.Context, c *Client, topic string, params ...any) (<-chan *T, error) {
	if err := c.connectWS(); err != nil {
		return nil, err
	}

	subReq := map[string]any{
		"jsonrpc": "2.0",
		"id":      c.reqID.Add(1),
		"method":  "eth_subscribe",
		"params":  append([]any{topic}, params...),
	}

	data, _ := sonic.Marshal(subReq)
	if err := c.wsWrite(data); err != nil {
		return nil, err
	}

	sub := &subscription[T]{
		ch:     make(chan *T, 100),
		client: c,
		topic:  topic,
	}

	c.subsMu.Lock()
	id := fmt.Sprintf("%d", subReq["id"])
	c.subs[id] = sub.cancel
	c.subsMu.Unlock()

	go sub.readLoop()

	return sub.ch, nil
}

func (c *Client) SubscribeNewHeads(ctx context.Context) (<-chan *BlockHeader, error) {
	return Subscribe[BlockHeader](ctx, c, "newHeads")
}

type subscription[T any] struct {
	ch        chan *T
	client    *Client
	topic     string
	cancelled atomic.Bool
}

func (s *subscription[T]) cancel() {
	s.cancelled.Store(true)
}

func (s *subscription[T]) readLoop() {
	defer close(s.ch)

	for {
		if s.cancelled.Load() {
			return
		}

		data, err := wsutil.ReadServerText(s.client.wsConn)
		if err != nil {
			if s.cancelled.Load() {
				return
			}
			s.client.wsActive.Store(false)

			for attempt := 1; attempt <= 10; attempt++ {
				if s.cancelled.Load() {
					return
				}
				backoff := time.Duration(attempt*attempt) * 500 * time.Millisecond
				if backoff > 30*time.Second {
					backoff = 30 * time.Second
				}
				time.Sleep(backoff)

				if err := s.client.connectWS(); err != nil {
					continue
				}

				subReq := map[string]any{
					"jsonrpc": "2.0",
					"id":      s.client.reqID.Add(1),
					"method":  "eth_subscribe",
					"params":  []any{s.topic},
				}
				subData, _ := sonic.Marshal(subReq)
				if writeErr := s.client.wsWrite(subData); writeErr != nil {
					s.client.wsActive.Store(false)
					continue
				}
				break
			}
			continue
		}

		for _, chunk := range splitJSONMessages(data) {
			s.processMessage(chunk)
		}
	}
}

func (s *subscription[T]) processMessage(data []byte) {
	var notif wsNotification
	if err := sonic.Unmarshal(data, &notif); err != nil {
		return
	}
	if notif.Params == nil {
		return
	}

	var result T
	if err := sonic.Unmarshal(notif.Params.Result, &result); err != nil {
		return
	}

	select {
	case s.ch <- &result:
	default:
	}
}

type wsNotification struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  *wsSubscription `json:"params"`
}

type wsSubscription struct {
	Subscription string          `json:"subscription"`
	Result       json.RawMessage `json:"result"`
}

func (c *Client) connectWS() error {
	if c.wsActive.Load() {
		return nil
	}

	c.wsMu.Lock()
	defer c.wsMu.Unlock()

	if c.wsActive.Load() {
		return nil
	}

	conn, _, _, err := ws.Dial(context.Background(), c.wsURL)
	if err != nil {
		return fmt.Errorf("ws dial: %w", err)
	}

	c.wsConn = conn
	c.wsActive.Store(true)
	return nil
}

func (c *Client) wsWrite(data []byte) error {
	c.wsMu.Lock()
	defer c.wsMu.Unlock()

	if !c.wsActive.Load() {
		return fmt.Errorf("ws not connected")
	}

	return wsutil.WriteClientText(c.wsConn, data)
}

func splitJSONMessages(data []byte) [][]byte {
	var results [][]byte
	depth := 0
	start := -1
	for i, b := range data {
		switch b {
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			depth--
			if depth == 0 && start >= 0 {
				results = append(results, data[start:i+1])
				start = -1
			}
		}
	}
	return results
}

type Block struct {
	Number       string   `json:"number"`
	Hash         string   `json:"hash"`
	ParentHash   string   `json:"parentHash"`
	Timestamp    string   `json:"timestamp"`
	Transactions []string `json:"transactions"`
	GasUsed      string   `json:"gasUsed"`
	GasLimit     string   `json:"gasLimit"`
}

type BlockHeader struct {
	Number     string `json:"number"`
	Hash       string `json:"hash"`
	ParentHash string `json:"parentHash"`
	Timestamp  string `json:"timestamp"`
}

type Log struct {
	Address          string   `json:"address"`
	Topics           []string `json:"topics"`
	Data             string   `json:"data"`
	BlockNumber      string   `json:"blockNumber"`
	TransactionHash  string   `json:"transactionHash"`
	TransactionIndex string   `json:"transactionIndex"`
	BlockHash        string   `json:"blockHash"`
	LogIndex         string   `json:"logIndex"`
	Removed          bool     `json:"removed"`
}

type Receipt struct {
	TransactionHash   string `json:"transactionHash"`
	TransactionIndex  string `json:"transactionIndex"`
	BlockHash         string `json:"blockHash"`
	BlockNumber       string `json:"blockNumber"`
	From              string `json:"from"`
	To                string `json:"to"`
	GasUsed           string `json:"gasUsed"`
	CumulativeGasUsed string `json:"cumulativeGasUsed"`
	Status            string `json:"status"`
	Logs              []Log  `json:"logs"`
}

type CallMsg struct {
	From     string `json:"from,omitempty"`
	To       string `json:"to"`
	Gas      uint64 `json:"gas,omitempty"`
	GasPrice string `json:"gasPrice,omitempty"`
	Value    string `json:"value,omitempty"`
	Data     string `json:"data"`
}

type FilterQuery struct {
	FromBlock string     `json:"fromBlock,omitempty"`
	ToBlock   string     `json:"toBlock,omitempty"`
	Addresses []string   `json:"addresses,omitempty"`
	Topics    [][]string `json:"topics,omitempty"`
}

func (c *Client) Stats() (requests, errors uint64) {
	return c.reqCount.Load(), c.errCount.Load()
}

func (c *Client) SignTransaction(tx *LegacyTx) ([]byte, error) {
	if c.Wallet == nil {
		return nil, fmt.Errorf("wallet not configured")
	}
	return c.Wallet.SignTransaction(tx)
}

func (c *Client) SignDynamicFeeTx(tx *DynamicFeeTx) ([]byte, error) {
	if c.Wallet == nil {
		return nil, fmt.Errorf("wallet not configured")
	}
	return c.Wallet.SignDynamicFeeTx(tx)
}

func (c *Client) GetNextNonce(ctx context.Context) (uint64, error) {
	if c.Nonce == nil {
		return 0, fmt.Errorf("nonce manager not configured")
	}
	if c.Wallet == nil {
		return 0, fmt.Errorf("wallet not configured")
	}
	return c.Nonce.Next(ctx, c, c.Wallet.Address.Hex())
}

func (c *Client) GetGasPrice() uint64 {
	if c.Gas == nil {
		return 0
	}
	return c.Gas.GetCurrentPrice()
}

func (c *Client) Close() error {
	if c.wsActive.Load() && c.wsConn != nil {
		c.wsConn.Close()
		c.wsActive.Store(false)
	}
	return nil
}
