package fasteth

import (
	"context"
	"fmt"

	"github.com/cryptoddev/fastabi"
)

// MulticallMode selects the ABI encoding strategy for multicall calls.
type MulticallMode int

const (
	// MulticallCustom uses custom ABI encoding with sequential element offsets.
	// Required for some BSC RPC nodes with non-standard ABI interpretation.
	MulticallCustom MulticallMode = iota
	// MulticallStandard uses standard ABI encoding via fastabi.
	MulticallStandard
)

var aggregateSelector = [4]byte{0x25, 0x2d, 0xba, 0x42}
var tryAggregateSelector = [4]byte{0xbc, 0xe3, 0x8b, 0xd7}

type MCCall struct {
	Target       fastabi.Address
	CallData     []byte
	AllowFailure bool
}

type Result struct {
	Success    bool
	ReturnData []byte
}

// Call defines a multicall request with ABI-typed parameters.
// Leave InputTypes/Inputs empty for functions with no arguments.
// Leave OutputTypes empty if you don't need decoding — raw bytes will be in ReturnData.
type Call struct {
	Target       fastabi.Address
	Signature    string
	InputTypes   []fastabi.ParamType
	Inputs       []any
	OutputTypes  []fastabi.ParamType
	AllowFailure bool
}

type BatchResult struct {
	Success    bool
	ReturnData []byte
	Decoded    []any
}

// Aggregate3 executes a batch of typed multicall requests.
// Calls are automatically split into batches of maxBatch size and run in parallel.
// If maxBatch <= 0, defaults to 100.
func (c *Client) Aggregate3(ctx context.Context, calls []Call, maxBatch int) ([]BatchResult, error) {
	if len(calls) == 0 {
		return nil, nil
	}
	rawCalls := c.typedToRaw(calls)
	rawResults, err := c.aggregate3(ctx, rawCalls, maxBatch)
	if err != nil {
		return nil, err
	}
	return c.decodeResults(rawResults, calls), nil
}

// TryAggregate executes a batch of typed multicall requests using tryAggregate.
// Unlike Aggregate3, individual call failures do not revert the entire batch.
// Calls are automatically split into batches of maxBatch size and run in parallel.
// If maxBatch <= 0, defaults to 100.
func (c *Client) TryAggregate(ctx context.Context, calls []Call, maxBatch int) ([]BatchResult, error) {
	if len(calls) == 0 {
		return nil, nil
	}
	rawCalls := c.typedToRaw(calls)
	rawResults, err := c.tryAggregate(ctx, rawCalls, maxBatch)
	if err != nil {
		return nil, err
	}
	return c.decodeResults(rawResults, calls), nil
}

func (c *Client) typedToRaw(calls []Call) []MCCall {
	raw := make([]MCCall, len(calls))
	for i, call := range calls {
		sel := Selector(call.Signature)
		data := make([]byte, 4, 4+len(call.Inputs)*32)
		copy(data, sel)
		if len(call.InputTypes) > 0 {
			data = append(data, fastabi.Encode(call.InputTypes, call.Inputs)...)
		}
		raw[i] = MCCall{
			Target:       call.Target,
			CallData:     data,
			AllowFailure: call.AllowFailure,
		}
	}
	return raw
}

func (c *Client) decodeResults(rawResults []Result, calls []Call) []BatchResult {
	results := make([]BatchResult, len(rawResults))
	for i, r := range rawResults {
		results[i].Success = r.Success
		results[i].ReturnData = r.ReturnData
		if r.Success && len(calls[i].OutputTypes) > 0 && len(r.ReturnData) > 0 {
			decoded, err := fastabi.Decode(calls[i].OutputTypes, r.ReturnData)
			if err == nil {
				results[i].Decoded = decoded
			}
		}
	}
	return results
}

func (c *Client) aggregate3(ctx context.Context, calls []MCCall, maxBatch int) ([]Result, error) {
	if len(calls) == 0 {
		return nil, nil
	}
	if maxBatch <= 0 {
		maxBatch = 100
	}
	return c.batchExec(ctx, calls, maxBatch, c.execAggregate3)
}

func (c *Client) tryAggregate(ctx context.Context, calls []MCCall, maxBatch int) ([]Result, error) {
	if len(calls) == 0 {
		return nil, nil
	}
	if maxBatch <= 0 {
		maxBatch = 100
	}
	return c.batchExec(ctx, calls, maxBatch, c.execTryAggregate)
}

type batchExecutor func(context.Context, []MCCall) ([]Result, error)

func (c *Client) batchExec(ctx context.Context, calls []MCCall, maxBatch int, exec batchExecutor) ([]Result, error) {
	numBatches := (len(calls) + maxBatch - 1) / maxBatch
	if numBatches == 1 {
		return exec(ctx, calls)
	}

	type batchResult struct {
		results []Result
		err     error
	}

	ch := make(chan batchResult, numBatches)

	for i := 0; i < numBatches; i++ {
		start := i * maxBatch
		end := start + maxBatch
		if end > len(calls) {
			end = len(calls)
		}
		batch := make([]MCCall, end-start)
		copy(batch, calls[start:end])

		go func() {
			select {
			case <-ctx.Done():
				ch <- batchResult{err: ctx.Err()}
			default:
				res, err := exec(ctx, batch)
				ch <- batchResult{results: res, err: err}
			}
		}()
	}

	var firstErr error
	out := make([]Result, 0, len(calls))
	for i := 0; i < numBatches; i++ {
		br := <-ch
		if br.err != nil {
			if firstErr == nil {
				firstErr = br.err
			}
			continue
		}
		out = append(out, br.results...)
	}

	if firstErr != nil && len(out) == 0 {
		return nil, firstErr
	}
	return out, nil
}

func (c *Client) execAggregate3(ctx context.Context, calls []MCCall) ([]Result, error) {
	calldata := c.buildAggregateCalldata(calls)
	hexData := "0x" + fastabi.BytesToHex(calldata)
	raw, err := c.CallContract(ctx, &CallMsg{
		To:   c.multicallAddr.Hex(),
		Data: hexData,
	}, 0)
	if err != nil {
		return nil, fmt.Errorf("aggregate3: %w", err)
	}

	return c.decodeAggregateReturn(raw, len(calls))
}

func (c *Client) execTryAggregate(ctx context.Context, calls []MCCall) ([]Result, error) {
	calldata := c.buildTryAggregateCalldata(calls)
	hexData := "0x" + fastabi.BytesToHex(calldata)
	raw, err := c.CallContract(ctx, &CallMsg{
		To:   c.multicallAddr.Hex(),
		Data: hexData,
	}, 0)
	if err != nil {
		return nil, fmt.Errorf("tryAggregate: %w", err)
	}

	return c.decodeTryAggregateReturn(raw), nil
}

// decodeAggregateReturn decodes the aggregate return format:
// (uint256 blockNumber, bytes[] returnData).
// Element offsets are relative to offset_table start.
// Returns expectedLen results, padding with empty ones if data is truncated.
func (c *Client) decodeAggregateReturn(raw []byte, expectedLen int) ([]Result, error) {
	if len(raw) < 64 {
		return make([]Result, expectedLen), nil
	}

	rdOffset := int(fastabi.ReadUint64At(raw, 32))
	if rdOffset+32 > len(raw) {
		return make([]Result, expectedLen), nil
	}

	numResults := int(fastabi.ReadUint64At(raw, rdOffset))
	if numResults == 0 {
		return make([]Result, expectedLen), nil
	}

	maxPossible := (len(raw) - rdOffset - 32) / 32
	if numResults > maxPossible {
		numResults = maxPossible
	}
	if numResults > expectedLen {
		numResults = expectedLen
	}

	results := make([]Result, numResults)
	for i := 0; i < numResults; i++ {
		elemOfs := int(fastabi.ReadUint64At(raw, rdOffset+32+i*32))
		elemStart := rdOffset + 32 + elemOfs
		if elemStart+32 > len(raw) {
			results[i] = Result{Success: true, ReturnData: nil}
			continue
		}
		dataLen := int(fastabi.ReadUint64At(raw, elemStart))
		if dataLen == 0 || elemStart+32+dataLen > len(raw) {
			results[i] = Result{Success: true, ReturnData: nil}
			continue
		}
		returnData := make([]byte, dataLen)
		copy(returnData, raw[elemStart+32:elemStart+32+dataLen])
		results[i] = Result{Success: true, ReturnData: returnData}
	}

	for len(results) < expectedLen {
		results = append(results, Result{Success: false, ReturnData: nil})
	}
	return results, nil
}

// decodeTryAggregateReturn decodes the return of tryAggregate(bool,(address,bytes)[]).
// Return is (bool success, bytes returnData)[] with no leading blockNumber.
func (c *Client) decodeTryAggregateReturn(raw []byte) []Result {
	if len(raw) < 64 {
		return make([]Result, 0)
	}

	rdOffset := int(fastabi.ReadUint64At(raw, 0))
	if rdOffset+32 > len(raw) {
		return make([]Result, 0)
	}

	numResults := int(fastabi.ReadUint64At(raw, rdOffset))
	if numResults == 0 {
		return make([]Result, 0)
	}

	maxPossible := (len(raw) - rdOffset - 32) / 32
	if numResults > maxPossible {
		numResults = maxPossible
	}

	results := make([]Result, numResults)
	for i := 0; i < numResults; i++ {
		elemOfs := int(fastabi.ReadUint64At(raw, rdOffset+32+i*32))
		elemStart := rdOffset + 32 + elemOfs
		if elemStart+64 > len(raw) {
			continue
		}

		success := raw[elemStart+31] != 0
		bytesOfs := int(fastabi.ReadUint64At(raw, elemStart+32))
		dataLenPos := elemStart + bytesOfs
		if dataLenPos+32 > len(raw) {
			continue
		}

		dataLen := int(fastabi.ReadUint64At(raw, dataLenPos))
		if dataLen == 0 {
			results[i] = Result{Success: success, ReturnData: nil}
			continue
		}

		dataPos := dataLenPos + 32
		if dataPos+dataLen > len(raw) {
			dataLen = len(raw) - dataPos
		}
		returnData := make([]byte, dataLen)
		copy(returnData, raw[dataPos:dataPos+dataLen])
		results[i] = Result{Success: success, ReturnData: returnData}
	}
	return results
}

func (c *Client) buildAggregateCalldata(calls []MCCall) []byte {
	if c.multicallMode == MulticallStandard {
		return c.buildAggregateCalldataStandard(calls)
	}
	return BuildAggregateCalldataCustom(calls)
}

func (c *Client) buildTryAggregateCalldata(calls []MCCall) []byte {
	if c.multicallMode == MulticallStandard {
		return c.buildTryAggregateCalldataStandard(calls)
	}
	return BuildTryAggregateCalldataCustom(calls)
}

func (c *Client) buildAggregateCalldataStandard(calls []MCCall) []byte {
	elems := make([]any, len(calls))
	for i, call := range calls {
		elems[i] = []any{[20]byte(call.Target), call.CallData}
	}
	encoded := fastabi.Encode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TAddress(), fastabi.TBytes()))},
		[]any{elems},
	)
	buf := make([]byte, 4, 4+len(encoded))
	copy(buf, aggregateSelector[:])
	return append(buf, encoded...)
}

func (c *Client) buildTryAggregateCalldataStandard(calls []MCCall) []byte {
	elems := make([]any, len(calls))
	for i, call := range calls {
		elems[i] = []any{[20]byte(call.Target), call.CallData}
	}
	encoded := fastabi.Encode(
		[]fastabi.ParamType{fastabi.TBool(), fastabi.TArray(fastabi.TTuple(fastabi.TAddress(), fastabi.TBytes()))},
		[]any{false, elems},
	)
	buf := make([]byte, 4, 4+len(encoded))
	copy(buf, tryAggregateSelector[:])
	return append(buf, encoded...)
}

// Some BSC RPC nodes use non-standard ABI where element offsets = N*32 (sequential)
// instead of standard ABI relative offsets.
func BuildAggregateCalldataCustom(calls []MCCall) []byte {
	n := len(calls)
	tailSize := 0
	callDataLens := make([]int, n)
	elemSizes := make([]int, n)
	for i, call := range calls {
		padded := ((len(call.CallData) + 31) / 32) * 32
		callDataLens[i] = padded
		elemSizes[i] = 96 + padded
		tailSize += elemSizes[i]
	}

	totalSize := 4 + 32 + 32 + n*32 + tailSize
	buf := make([]byte, totalSize)

	copy(buf, aggregateSelector[:])
	setUint256(buf, 4, 0x20)
	setUint256(buf, 36, uint64(n))

	curOfs := uint64(n * 32)
	for i := 0; i < n; i++ {
		setUint256(buf, 68+i*32, curOfs)
		curOfs += uint64(elemSizes[i])
	}

	pos := 68 + n*32
	for i, call := range calls {
		copy(buf[pos+12:], call.Target[:])
		pos += 32
		setUint256(buf, pos, 0x40)
		pos += 32
		setUint256(buf, pos, uint64(len(call.CallData)))
		pos += 32
		copy(buf[pos:], call.CallData)
		pos += callDataLens[i]
	}
	return buf
}

func BuildTryAggregateCalldataCustom(calls []MCCall) []byte {
	n := len(calls)
	tailSize := 0
	elemSizes := make([]int, n)
	callDataLens := make([]int, n)
	for i, call := range calls {
		padded := ((len(call.CallData) + 31) / 32) * 32
		callDataLens[i] = padded
		elemSizes[i] = 96 + padded
		tailSize += elemSizes[i]
	}

	totalSize := 4 + 32 + 32 + 32 + n*32 + tailSize
	buf := make([]byte, totalSize)

	copy(buf, tryAggregateSelector[:])
	setUint256(buf, 4, 0)
	setUint256(buf, 36, 0x40)
	setUint256(buf, 68, uint64(n))

	curOfs := uint64(n * 32)
	for i := 0; i < n; i++ {
		setUint256(buf, 100+i*32, curOfs)
		curOfs += uint64(elemSizes[i])
	}

	pos := 100 + n*32
	for i, call := range calls {
		copy(buf[pos+12:], call.Target[:])
		pos += 32
		setUint256(buf, pos, 0x40)
		pos += 32
		setUint256(buf, pos, uint64(len(call.CallData)))
		pos += 32
		copy(buf[pos:], call.CallData)
		pos += callDataLens[i]
	}
	return buf
}

func setUint256(buf []byte, pos int, v uint64) {
	buf[pos+24] = byte(v >> 56)
	buf[pos+25] = byte(v >> 48)
	buf[pos+26] = byte(v >> 40)
	buf[pos+27] = byte(v >> 32)
	buf[pos+28] = byte(v >> 24)
	buf[pos+29] = byte(v >> 16)
	buf[pos+30] = byte(v >> 8)
	buf[pos+31] = byte(v)
}

// Selector computes the 4-byte ABI selector for a function signature.
func Selector(sig string) []byte {
	h, _ := fastabi.DecodeSignature(sig)
	return h[:4]
}

func BuildCall(target fastabi.Address, sig string) Call {
	return Call{
		Target:    target,
		Signature: sig,
	}
}

func BuildCallWithArgs(target fastabi.Address, sig string, inputTypes []fastabi.ParamType, inputs []any) Call {
	return Call{
		Target:     target,
		Signature:  sig,
		InputTypes: inputTypes,
		Inputs:     inputs,
	}
}

func WithMulticallMode(mode MulticallMode) ClientOption {
	return func(c *Client) {
		c.multicallMode = mode
	}
}
