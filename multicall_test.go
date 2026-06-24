package fasteth

import (
	"context"
	"testing"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelector(t *testing.T) {
	tests := []struct {
		sig      string
		expected []byte
	}{
		{"factory()", []byte{0xc4, 0x5a, 0x01, 0x55}},
		{"token0()", []byte{0x0d, 0xfe, 0x16, 0x81}},
		{"token1()", []byte{0xd2, 0x12, 0x20, 0xa7}},
		{"getReserves()", []byte{0x09, 0x02, 0xf1, 0xac}},
		{"symbol()", []byte{0x95, 0xd8, 0x9b, 0x41}},
		{"name()", []byte{0x06, 0xfd, 0xde, 0x03}},
		{"decimals()", []byte{0x31, 0x3c, 0xe5, 0x67}},
		{"slot0()", []byte{0x38, 0x50, 0xc7, 0xbd}},
		{"liquidity()", []byte{0x1a, 0x68, 0x65, 0x02}},
		{"fee()", []byte{0xdd, 0xca, 0x3f, 0x43}},
		{"balanceOf(address)", []byte{0x70, 0xa0, 0x82, 0x31}},
		{"totalSupply()", []byte{0x18, 0x16, 0x0d, 0xdd}},
	}
	for _, tt := range tests {
		t.Run(tt.sig, func(t *testing.T) {
			got := Selector(tt.sig)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestSelector_EdgeCases(t *testing.T) {
	sel := Selector("")
	assert.Len(t, sel, 4)

	longSig := "veryLongFunctionNameWithManyCharacters(bytes32,address,uint256,bytes)"
	sel = Selector(longSig)
	assert.Len(t, sel, 4)
}

func TestBuildCall(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0xcA143Ce32Fe78f1f7019d7d551a6402fC5350c73")
	call := BuildCall(addr, "factory()")
	assert.Equal(t, addr, call.Target)
	assert.Equal(t, "factory()", call.Signature)
	assert.Empty(t, call.InputTypes)
	assert.Empty(t, call.Inputs)
	assert.Empty(t, call.OutputTypes)
	assert.False(t, call.AllowFailure)
}

func TestBuildCall_Token0(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0xcA143Ce32Fe78f1f7019d7d551a6402fC5350c73")
	call := BuildCall(addr, "token0()")
	assert.Equal(t, addr, call.Target)
	assert.Equal(t, "token0()", call.Signature)
}

func TestBuildCallWithArgs(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	arg, _ := fastabi.ParseAddress("0xabcdefabcdefabcdefabcdefabcdefabcdefabcd")
	call := BuildCallWithArgs(addr, "transfer(address,uint256)",
		[]fastabi.ParamType{fastabi.TAddress(), fastabi.TUint256()},
		[]any{arg, fastabi.NewU64(100)},
	)
	assert.Equal(t, addr, call.Target)
	assert.Equal(t, "transfer(address,uint256)", call.Signature)
	assert.Len(t, call.InputTypes, 2)
	assert.Len(t, call.Inputs, 2)
	assert.False(t, call.AllowFailure)
}

func TestBuildCallWithArgs_EmptyArgs(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0xcA143Ce32Fe78f1f7019d7d551a6402fC5350c73")
	call := BuildCallWithArgs(addr, "symbol()", nil, nil)
	assert.Equal(t, addr, call.Target)
	assert.Nil(t, call.InputTypes)
	assert.Nil(t, call.Inputs)
}

func TestBuildCallWithArgs_NilTypes(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	call := BuildCallWithArgs(addr, "allowance(address,address)", nil, nil)
	assert.NotNil(t, call)
	assert.Equal(t, addr, call.Target)
	assert.Nil(t, call.InputTypes)
	assert.Nil(t, call.Inputs)
}

func TestMCCall_DefaultValues(t *testing.T) {
	var mc MCCall
	assert.True(t, mc.Target.IsZero())
	assert.Nil(t, mc.CallData)
	assert.False(t, mc.AllowFailure)
}

func TestMCCall_WithValues(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	mc := MCCall{
		Target:       addr,
		CallData:     []byte{0xde, 0xad, 0xbe, 0xef},
		AllowFailure: true,
	}
	assert.Equal(t, addr, mc.Target)
	assert.Equal(t, []byte{0xde, 0xad, 0xbe, 0xef}, mc.CallData)
	assert.True(t, mc.AllowFailure)
}

func TestMCCall_ZeroAddress(t *testing.T) {
	mc := MCCall{
		Target:       fastabi.Address{},
		CallData:     nil,
		AllowFailure: false,
	}
	assert.True(t, mc.Target.IsZero())
	assert.Nil(t, mc.CallData)
}

func TestCall_DefaultValues(t *testing.T) {
	var c Call
	assert.True(t, c.Target.IsZero())
	assert.Empty(t, c.Signature)
	assert.Nil(t, c.InputTypes)
	assert.Nil(t, c.Inputs)
	assert.Nil(t, c.OutputTypes)
	assert.False(t, c.AllowFailure)
}

func TestCall_WithAllowFailure(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	call := Call{
		Target:       addr,
		Signature:    "token0()",
		AllowFailure: true,
	}
	assert.True(t, call.AllowFailure)
}

func TestCall_WithOutputTypes(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	call := Call{
		Target:      addr,
		Signature:   "balanceOf(address)",
		InputTypes:  []fastabi.ParamType{fastabi.TAddress()},
		Inputs:      []any{fastabi.Address{0x11}},
		OutputTypes: []fastabi.ParamType{fastabi.TUint256()},
	}
	assert.Len(t, call.OutputTypes, 1)
}

func TestResult_DefaultValues(t *testing.T) {
	var r Result
	assert.False(t, r.Success)
	assert.Nil(t, r.ReturnData)
}

func TestResult_Success(t *testing.T) {
	r := Result{
		Success:    true,
		ReturnData: []byte{0x01, 0x02, 0x03},
	}
	assert.True(t, r.Success)
	assert.Equal(t, []byte{0x01, 0x02, 0x03}, r.ReturnData)
}

func TestResult_Failure(t *testing.T) {
	r := Result{
		Success:    false,
		ReturnData: nil,
	}
	assert.False(t, r.Success)
	assert.Nil(t, r.ReturnData)
}

func TestResult_EmptyReturnData(t *testing.T) {
	r := Result{
		Success:    true,
		ReturnData: []byte{},
	}
	assert.True(t, r.Success)
	assert.Empty(t, r.ReturnData)
}

func TestBatchResult_DefaultValues(t *testing.T) {
	var br BatchResult
	assert.False(t, br.Success)
	assert.Nil(t, br.ReturnData)
	assert.Nil(t, br.Decoded)
}

func TestBatchResult_SuccessDecoded(t *testing.T) {
	br := BatchResult{
		Success:    true,
		ReturnData: []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x2a},
		Decoded:    []any{fastabi.NewU64(42)},
	}
	assert.True(t, br.Success)
	assert.NotEmpty(t, br.ReturnData)
	assert.Len(t, br.Decoded, 1)
}

func TestBatchResult_Failure(t *testing.T) {
	br := BatchResult{Success: false}
	assert.False(t, br.Success)
	assert.Nil(t, br.ReturnData)
	assert.Nil(t, br.Decoded)
}

func TestBatchResult_DecodedNil(t *testing.T) {
	br := BatchResult{
		Success:    true,
		ReturnData: []byte{},
		Decoded:    nil,
	}
	assert.True(t, br.Success)
	assert.Empty(t, br.ReturnData)
	assert.Nil(t, br.Decoded)
}

func TestBatchResult_MultipleDecoded(t *testing.T) {
	br := BatchResult{
		Success:    true,
		ReturnData: make([]byte, 64),
		Decoded:    []any{fastabi.NewU64(100), fastabi.NewU64(200)},
	}
	assert.Len(t, br.Decoded, 2)
}

func TestAggregate3_EmptyCalls(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	results, err := c.Aggregate3(context.Background(), nil, 100)
	require.NoError(t, err)
	assert.Nil(t, results)

	results, err = c.Aggregate3(context.Background(), []Call{}, 100)
	require.NoError(t, err)
	assert.Nil(t, results)
}

func TestAggregate3_DefaultBatchSize(t *testing.T) {
	maxBatch := 0
	if maxBatch <= 0 {
		maxBatch = 100
	}
	assert.Equal(t, 100, maxBatch)

	totalCalls := 50
	numBatches := (totalCalls + maxBatch - 1) / maxBatch
	assert.Equal(t, 1, numBatches)
}

func TestAggregate3_HTTPError(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "")
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	_, err := c.Aggregate3(context.Background(), []Call{{Target: addr, Signature: "token0()"}}, 100)
	require.Error(t, err)
}

func TestBatching_ExactDivision(t *testing.T) {
	assert.Equal(t, 1, (100+100-1)/100)
	assert.Equal(t, 2, (200+100-1)/100)
}

func TestBatching_UnevenDivision(t *testing.T) {
	assert.Equal(t, 2, (150+100-1)/100)
	assert.Equal(t, 2, (101+100-1)/100)
}

func TestBatching_SingleElementBatches(t *testing.T) {
	assert.Equal(t, 5, (5+1-1)/1)
}

func TestBatching_LargeBatches(t *testing.T) {
	assert.Equal(t, 4, (1000+250-1)/250)
	assert.Equal(t, 1, (1000+1000-1)/1000)
}

func TestBatching_ZeroCalls(t *testing.T) {
	assert.Equal(t, 0, (0+100-1)/100)
}

func TestAggregate3Selector(t *testing.T) {
	assert.Equal(t, []byte{0x25, 0x2d, 0xba, 0x42}, aggregateSelector[:])
}

func TestExecAggregate3_EmptyCalls(t *testing.T) {
	elems := make([]any, 0)
	calldata := make([]byte, 4)
	copy(calldata, aggregateSelector[:])
	calldata = append(calldata, fastabi.Encode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(
			fastabi.TAddress(),
			fastabi.TBytes(),
		))},
		[]any{elems},
	)...)
	assert.NotEmpty(t, calldata)
	assert.Equal(t, byte(0x25), calldata[0])
	assert.Equal(t, byte(0x2d), calldata[1])
	assert.Equal(t, byte(0xba), calldata[2])
	assert.Equal(t, byte(0x42), calldata[3])
	assert.Greater(t, len(calldata), 4)

	types := []fastabi.ParamType{fastabi.TArray(fastabi.TTuple(
		fastabi.TAddress(),
		fastabi.TBytes(),
	))}
	decoded, err := fastabi.Decode(types, calldata[4:])
	require.NoError(t, err)
	require.Len(t, decoded, 1)
	arr, ok := decoded[0].([]any)
	require.True(t, ok)
	assert.Empty(t, arr)
}

func TestExecAggregate3_SingleCallEncode(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	callData := []byte{0x0d, 0xfe, 0x16, 0x81}

	encoded := fastabi.Encode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(
			fastabi.TAddress(),
			fastabi.TBytes(),
		))},
		[]any{[]any{[]any{[20]byte(addr), callData}}},
	)
	assert.NotEmpty(t, encoded)

	types := []fastabi.ParamType{fastabi.TArray(fastabi.TTuple(
		fastabi.TAddress(),
		fastabi.TBytes(),
	))}
	decoded, err := fastabi.Decode(types, encoded)
	require.NoError(t, err)
	require.Len(t, decoded, 1)

	arr, ok := decoded[0].([]any)
	require.True(t, ok)
	require.Len(t, arr, 1)
	tuple, ok := arr[0].([]any)
	require.True(t, ok)
	require.Len(t, tuple, 2)

	target, ok := tuple[0].(fastabi.Address)
	require.True(t, ok)
	assert.Equal(t, addr, target)

	returnedCallData, ok := tuple[1].([]byte)
	require.True(t, ok)
	assert.Equal(t, callData, returnedCallData)
}

func TestExecAggregate3_MultipleCallsEncode(t *testing.T) {
	addr1, _ := fastabi.ParseAddress("0x1111111111111111111111111111111111111111")
	addr2, _ := fastabi.ParseAddress("0x2222222222222222222222222222222222222222")

	encoded := fastabi.Encode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(
			fastabi.TAddress(),
			fastabi.TBytes(),
		))},
		[]any{[]any{
			[]any{[20]byte(addr1), []byte{0x01}},
			[]any{[20]byte(addr2), []byte{0x02}},
		}},
	)

	types := []fastabi.ParamType{fastabi.TArray(fastabi.TTuple(
		fastabi.TAddress(),
		fastabi.TBytes(),
	))}
	decoded, err := fastabi.Decode(types, encoded)
	require.NoError(t, err)
	require.Len(t, decoded, 1)

	arr, ok := decoded[0].([]any)
	require.True(t, ok)
	require.Len(t, arr, 2)

	t1, _ := arr[0].([]any)
	assert.Equal(t, addr1, t1[0].(fastabi.Address))
	assert.Equal(t, []byte{0x01}, t1[1].([]byte))

	t2, _ := arr[1].([]any)
	assert.Equal(t, addr2, t2[0].(fastabi.Address))
	assert.Equal(t, []byte{0x02}, t2[1].([]byte))
}

func TestDecodeAggregate3Response_SingleSuccess(t *testing.T) {
	encoded := fastabi.Encode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		[]any{[]any{
			[]any{true, []byte{0xde, 0xad, 0xbe, 0xef}},
		}},
	)

	vals, err := fastabi.Decode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		encoded,
	)
	require.NoError(t, err)
	require.Len(t, vals, 1)
	arr, ok := vals[0].([]any)
	require.True(t, ok)
	require.Len(t, arr, 1)
	tuple, ok := arr[0].([]any)
	require.True(t, ok)
	assert.True(t, tuple[0].(bool))
	assert.Equal(t, []byte{0xde, 0xad, 0xbe, 0xef}, tuple[1].([]byte))
}

func TestDecodeAggregate3Response_Failure(t *testing.T) {
	encoded := fastabi.Encode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		[]any{[]any{
			[]any{false, []byte{}},
		}},
	)

	vals, err := fastabi.Decode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		encoded,
	)
	require.NoError(t, err)
	arr, ok := vals[0].([]any)
	require.True(t, ok)
	require.Len(t, arr, 1)
	tuple, ok := arr[0].([]any)
	require.True(t, ok)
	assert.False(t, tuple[0].(bool))
	assert.Empty(t, tuple[1].([]byte))
}

func TestDecodeAggregate3Response_Multiple(t *testing.T) {
	encoded := fastabi.Encode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		[]any{[]any{
			[]any{true, []byte{0x01}},
			[]any{false, []byte{}},
			[]any{true, []byte{0x03, 0x04}},
		}},
	)

	vals, err := fastabi.Decode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		encoded,
	)
	require.NoError(t, err)
	arr, ok := vals[0].([]any)
	require.True(t, ok)
	require.Len(t, arr, 3)

	results := make([]Result, len(arr))
	for i := 0; i < len(arr); i++ {
		tuple, ok := arr[i].([]any)
		require.True(t, ok)
		require.Len(t, tuple, 2)
		success, _ := tuple[0].(bool)
		returnData, _ := tuple[1].([]byte)
		results[i] = Result{Success: success, ReturnData: returnData}
	}

	assert.True(t, results[0].Success)
	assert.Equal(t, []byte{0x01}, results[0].ReturnData)
	assert.False(t, results[1].Success)
	assert.Empty(t, results[1].ReturnData)
	assert.True(t, results[2].Success)
	assert.Equal(t, []byte{0x03, 0x04}, results[2].ReturnData)
}

func TestDecodeAggregate3Response_EmptyArray(t *testing.T) {
	encoded := fastabi.Encode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		[]any{[]any{}},
	)

	vals, err := fastabi.Decode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		encoded,
	)
	require.NoError(t, err)
	arr, ok := vals[0].([]any)
	require.True(t, ok)
	assert.Empty(t, arr)
}

func TestDecodeAggregate3Response_LargeData(t *testing.T) {
	largeData := make([]byte, 1000)
	for i := range largeData {
		largeData[i] = byte(i)
	}

	encoded := fastabi.Encode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		[]any{[]any{
			[]any{true, largeData},
		}},
	)

	vals, err := fastabi.Decode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		encoded,
	)
	require.NoError(t, err)
	arr, ok := vals[0].([]any)
	require.True(t, ok)
	require.Len(t, arr, 1)
	tuple, ok := arr[0].([]any)
	require.True(t, ok)
	returnedData, ok := tuple[1].([]byte)
	require.True(t, ok)
	assert.Equal(t, largeData, returnedData)
}

func TestDecodeAggregate3Response_ManyResults(t *testing.T) {
	n := 100
	results := make([]any, n)
	for i := 0; i < n; i++ {
		results[i] = []any{true, []byte{byte(i)}}
	}

	encoded := fastabi.Encode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		[]any{results},
	)

	vals, err := fastabi.Decode(
		[]fastabi.ParamType{fastabi.TArray(fastabi.TTuple(fastabi.TBool(), fastabi.TBytes()))},
		encoded,
	)
	require.NoError(t, err)
	arr, ok := vals[0].([]any)
	require.True(t, ok)
	assert.Len(t, arr, n)
}

func TestAggregate3_EncodeDecodeCycle(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")

	call := BuildCall(addr, "token0()")

	sel := Selector("token0()")
	assert.Equal(t, []byte{0x0d, 0xfe, 0x16, 0x81}, sel)

	mccall := MCCall{
		Target:       addr,
		CallData:     sel,
		AllowFailure: call.AllowFailure,
	}
	assert.Equal(t, addr, mccall.Target)
	assert.Equal(t, []byte{0x0d, 0xfe, 0x16, 0x81}, mccall.CallData)
	assert.False(t, mccall.AllowFailure)
}

func TestAggregate3_EncodeWithInputs(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	arg, _ := fastabi.ParseAddress("0xabcdefabcdefabcdefabcdefabcdefabcdefabcd")

	call := BuildCallWithArgs(addr, "transfer(address,uint256)",
		[]fastabi.ParamType{fastabi.TAddress(), fastabi.TUint256()},
		[]any{arg, fastabi.NewU64(100)},
	)

	sel := Selector("transfer(address,uint256)")
	data := make([]byte, 4)
	copy(data, sel)
	args := fastabi.Encode(call.InputTypes, call.Inputs)
	data = append(data, args...)

	assert.Len(t, data, 4+64)

	decodedArgs, err := fastabi.Decode([]fastabi.ParamType{fastabi.TAddress(), fastabi.TUint256()}, data[4:])
	require.NoError(t, err)
	require.Len(t, decodedArgs, 2)
	decodedAddr, ok := decodedArgs[0].(fastabi.Address)
	require.True(t, ok)
	assert.Equal(t, arg, decodedAddr)
}

func TestAggregate3_EncodeWithNoInputs(t *testing.T) {
	addr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	call := BuildCallWithArgs(addr, "symbol()", nil, nil)

	sel := Selector("symbol()")
	data := make([]byte, 4)
	copy(data, sel)
	assert.Len(t, data, 4)
	assert.Nil(t, call.InputTypes)
	assert.Nil(t, call.Inputs)
}

func TestTupleType_AddressBytes(t *testing.T) {
	paramType := fastabi.TTuple(
		fastabi.TAddress(),
		fastabi.TBytes(),
	)
	assert.NotNil(t, paramType)
}

func TestTupleType_BoolBytes(t *testing.T) {
	paramType := fastabi.TTuple(
		fastabi.TBool(),
		fastabi.TBytes(),
	)
	assert.NotNil(t, paramType)
}

func TestArrayOfTuples(t *testing.T) {
	paramType := fastabi.TArray(fastabi.TTuple(
		fastabi.TAddress(),
		fastabi.TBytes(),
	))
	assert.NotNil(t, paramType)
}
