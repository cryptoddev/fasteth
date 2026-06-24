package fasteth

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"testing"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseEvent_Transfer(t *testing.T) {
	d, err := ParseEvent("Transfer(address indexed from, address indexed to, uint256 value)")
	require.NoError(t, err)
	require.NotNil(t, d)

	assert.Equal(t, "Transfer", d.Signature[:8])
	assert.Len(t, d.Topic0, 32)
	assert.Equal(t, 3, len(d.Inputs))

	assert.True(t, d.Inputs[0].Indexed)
	assert.Equal(t, "from", d.Inputs[0].Name)
	assert.Equal(t, fastabi.KindAddress, d.Inputs[0].Type.Kind)

	assert.True(t, d.Inputs[1].Indexed)
	assert.Equal(t, "to", d.Inputs[1].Name)

	assert.False(t, d.Inputs[2].Indexed)
	assert.Equal(t, "value", d.Inputs[2].Name)
	assert.Equal(t, fastabi.KindUint256, d.Inputs[2].Type.Kind)

	expectedTopic0, err := fastabi.DecodeSignature("Transfer(address,address,uint256)")
	require.NoError(t, err)
	assert.Equal(t, expectedTopic0, d.Topic0)
}

func TestParseEvent_NoParams(t *testing.T) {
	d, err := ParseEvent("Deposit()")
	require.NoError(t, err)
	assert.Equal(t, "Deposit()", d.Signature)
	assert.Empty(t, d.Inputs)
}

func TestParseEvent_NoIndexed(t *testing.T) {
	d, err := ParseEvent("Swap(uint256 amount0Out, uint256 amount1Out, address to, bytes data)")
	require.NoError(t, err)
	assert.Equal(t, 4, len(d.Inputs))
	for _, p := range d.Inputs {
		assert.False(t, p.Indexed)
	}
}

func TestParseEvent_Invalid(t *testing.T) {
	_, err := ParseEvent("NoParens")
	assert.Error(t, err)

	_, err = ParseEvent("(empty name)")
	assert.Error(t, err)

	_, err = ParseEvent("BadType(invalid_type x)")
	assert.Error(t, err)
}

func TestEventDecoder_Decode_Transfer(t *testing.T) {
	d, err := ParseEvent("Transfer(address indexed from, address indexed to, uint256 value)")
	require.NoError(t, err)

	fromAddr := fastabi.MustParseAddress("0x1234567890123456789012345678901234567890")
	toAddr := fastabi.MustParseAddress("0xabcdefabcdefabcdefabcdefabcdefabcdefabcd")
	value := big.NewInt(1e18)

	topic0 := d.Topic0
	fromTopic := make([]byte, 32)
	copy(fromTopic[12:], fromAddr[:])
	toTopic := make([]byte, 32)
	copy(toTopic[12:], toAddr[:])

	encoded := fastabi.Encode1(fastabi.TUint256(), value)

	log := Log{
		Topics: []string{
			"0x" + hex.EncodeToString(topic0[:]),
			"0x" + hex.EncodeToString(fromTopic),
			"0x" + hex.EncodeToString(toTopic),
		},
		Data: "0x" + hex.EncodeToString(encoded),
	}

	result, err := d.Decode(log)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, fromAddr, result["from"])
	assert.Equal(t, toAddr, result["to"])

	decodedVal, ok := result["value"].(*fastabi.U256)
	require.True(t, ok, "value should be *fastabi.U256")
	assert.Equal(t, value.String(), decodedVal.ToBig().String())
}

func TestEventDecoder_Decode_Topic0Mismatch(t *testing.T) {
	d, err := ParseEvent("Transfer(address indexed from, address indexed to, uint256 value)")
	require.NoError(t, err)

	log := Log{
		Topics: []string{"0x0000000000000000000000000000000000000000000000000000000000000000"},
		Data:   "0x",
	}

	_, err = d.Decode(log)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "topic0 mismatch")
}

func TestEventDecoder_Decode_NoTopics(t *testing.T) {
	d, err := ParseEvent("Transfer(address indexed from, address indexed to, uint256 value)")
	require.NoError(t, err)

	log := Log{
		Topics: []string{},
		Data:   "0x",
	}

	_, err = d.Decode(log)
	assert.Error(t, err)
}

func TestEventDecoder_Decode_OnlyIndexed(t *testing.T) {
	d, err := ParseEvent("Approval(address indexed owner, address indexed spender, uint256 indexed value)")
	require.NoError(t, err)

	owner := fastabi.MustParseAddress("0x1111111111111111111111111111111111111111")
	spender := fastabi.MustParseAddress("0x2222222222222222222222222222222222222222")

	ownerTopic := make([]byte, 32)
	copy(ownerTopic[12:], owner[:])
	spenderTopic := make([]byte, 32)
	copy(spenderTopic[12:], spender[:])

	valueTopic := make([]byte, 32)
	valueTopic[31] = 0x01

	log := Log{
		Topics: []string{
			"0x" + hex.EncodeToString(d.Topic0[:]),
			"0x" + hex.EncodeToString(ownerTopic),
			"0x" + hex.EncodeToString(spenderTopic),
			"0x" + hex.EncodeToString(valueTopic),
		},
		Data: "0x",
	}

	result, err := d.Decode(log)
	require.NoError(t, err)

	assert.Equal(t, owner, result["owner"])
	assert.Equal(t, spender, result["spender"])
	assert.NotNil(t, result["value"])
}

func TestEventDecoder_Decode_NonIndexedOnly(t *testing.T) {
	d, err := ParseEvent("Data(uint256 a, address b, bytes32 c)")
	require.NoError(t, err)

	log := Log{
		Topics: []string{"0x" + hex.EncodeToString(d.Topic0[:])},
		Data:   "0x",
	}

	_, err = d.Decode(log)
	assert.Error(t, err)
}

func TestParseEvent_SignatureRoundtrip(t *testing.T) {
	sigs := []string{
		"Transfer(address indexed from, address indexed to, uint256 value)",
		"Approval(address indexed owner, address indexed spender, uint256 value)",
		"Swap(address indexed sender, uint256 amount0In, uint256 amount1In, uint256 amount0Out, uint256 amount1Out, address indexed to)",
		"Deposit()",
		"Mint(address indexed sender, uint256 amount0, uint256 amount1)",
	}

	for _, sig := range sigs {
		t.Run(fmt.Sprintf("%.20s", sig), func(t *testing.T) {
			d, err := ParseEvent(sig)
			require.NoError(t, err)
			require.NotNil(t, d)
			assert.NotEmpty(t, d.Signature)
			assert.NotEmpty(t, d.Topic0)
		})
	}
}

func TestParseEvent_WithNames(t *testing.T) {
	d, err := ParseEvent("Transfer(address indexed from, address indexed to, uint256 value)")
	require.NoError(t, err)
	assert.Equal(t, "from", d.Inputs[0].Name)
	assert.Equal(t, "to", d.Inputs[1].Name)
	assert.Equal(t, "value", d.Inputs[2].Name)
}

func TestDecodeIndexedParam_Bool(t *testing.T) {
	d, err := ParseEvent("Result(bool indexed flag, address indexed addr)")
	require.NoError(t, err)

	topicTrue := make([]byte, 32)
	topicTrue[31] = 1

	addr := fastabi.MustParseAddress("0x1111111111111111111111111111111111111111")
	addrTopic := make([]byte, 32)
	copy(addrTopic[12:], addr[:])

	log := Log{
		Topics: []string{
			"0x" + hex.EncodeToString(d.Topic0[:]),
			"0x" + hex.EncodeToString(topicTrue),
			"0x" + hex.EncodeToString(addrTopic),
		},
		Data: "0x",
	}

	result, err := d.Decode(log)
	require.NoError(t, err)
	assert.Equal(t, true, result["flag"])
	assert.Equal(t, addr, result["addr"])
}

func TestDecodeIndexedParam_Bytes32(t *testing.T) {
	d, err := ParseEvent("Data(bytes32 indexed id)")
	require.NoError(t, err)

	var id [32]byte
	id[0] = 0xab
	id[31] = 0xcd

	log := Log{
		Topics: []string{
			"0x" + hex.EncodeToString(d.Topic0[:]),
			"0x" + hex.EncodeToString(id[:]),
		},
		Data: "0x",
	}

	result, err := d.Decode(log)
	require.NoError(t, err)
	assert.Equal(t, id, result["id"])
}

func TestDecodeIndexedParam_Uint64(t *testing.T) {
	d, err := ParseEvent("Transfer(uint64 indexed val)")
	require.NoError(t, err)

	topic := make([]byte, 32)
	topic[31] = 42

	log := Log{
		Topics: []string{
			"0x" + hex.EncodeToString(d.Topic0[:]),
			"0x" + hex.EncodeToString(topic),
		},
		Data: "0x",
	}

	result, err := d.Decode(log)
	require.NoError(t, err)
	assert.Equal(t, uint64(42), result["val"])
}

func TestDecodeIndexedParam_Int256(t *testing.T) {
	d, err := ParseEvent("Transfer(int256 indexed val)")
	require.NoError(t, err)

	topic := make([]byte, 32)
	for i := range topic {
		topic[i] = 0xff
	}

	log := Log{
		Topics: []string{
			"0x" + hex.EncodeToString(d.Topic0[:]),
			"0x" + hex.EncodeToString(topic),
		},
		Data: "0x",
	}

	result, err := d.Decode(log)
	require.NoError(t, err)
	val, ok := result["val"].(*big.Int)
	require.True(t, ok)
	assert.Equal(t, int64(-1), val.Int64())
}

func TestDecodeIndexedParam_DynamicType(t *testing.T) {
	d, err := ParseEvent("Log(string indexed s)")
	require.NoError(t, err)

	hash := keccak256([]byte("hello"))
	topic := make([]byte, 32)
	copy(topic, hash)

	log := Log{
		Topics: []string{
			"0x" + hex.EncodeToString(d.Topic0[:]),
			"0x" + hex.EncodeToString(topic),
		},
		Data: "0x",
	}

	result, err := d.Decode(log)
	require.NoError(t, err)
	val, ok := result["s"].([32]byte)
	require.True(t, ok)
	assert.Equal(t, hash, val[:])
}

func TestSplitEventParts_Nested(t *testing.T) {
	parts := splitEventParts("(uint256 a, address b) indexed pair, uint256 value")
	assert.Equal(t, 2, len(parts))
	assert.Contains(t, parts[0], "(uint256")
	assert.Contains(t, parts[1], "uint256")
}

func TestEventDecoder_ParamKey(t *testing.T) {
	p := EventParam{Name: "", Type: fastabi.TUint256()}
	key := paramKey(p)
	assert.Equal(t, "uint256", key)

	p2 := EventParam{Name: "value", Type: fastabi.TUint256()}
	key2 := paramKey(p2)
	assert.Equal(t, "value", key2)
}

func TestClient_SignDynamicFeeTx_Success(t *testing.T) {
	w, err := NewWalletFromPrivateKey("ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80")
	require.NoError(t, err)
	c := &Client{Wallet: w}

	toAddr := fastabi.MustParseAddress("0x1234567890123456789012345678901234567890")
	tx := &DynamicFeeTx{
		ChainID:              56,
		Nonce:                0,
		MaxPriorityFeePerGas: big.NewInt(1e9),
		MaxFeePerGas:         big.NewInt(20e9),
		Gas:                  21000,
		To:                   (*[20]byte)(&toAddr),
		Value:                big.NewInt(1e18),
	}

	sig, err := c.SignDynamicFeeTx(tx)
	require.NoError(t, err)
	require.NotNil(t, sig)
	assert.Equal(t, byte(0x02), sig[0])
}

func TestEventDecoder_Decode_MissingIndexedTopic(t *testing.T) {
	d, err := ParseEvent("Transfer(address indexed from, address indexed to, uint256 value)")
	require.NoError(t, err)

	log := Log{
		Topics: []string{
			"0x" + hex.EncodeToString(d.Topic0[:]),
			"0x0000000000000000000000000000000000000000000000000000000000000001",
		},
		Data: "0x0000000000000000000000000000000000000000000000000000000000000001",
	}

	_, err = d.Decode(log)
	assert.Error(t, err)
}
