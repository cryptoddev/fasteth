package fasteth

import (
	"math/big"
	"testing"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLegacyTx_DefaultValues(t *testing.T) {
	tx := &LegacyTx{}
	assert.Equal(t, uint64(0), tx.Nonce)
	assert.Nil(t, tx.GasPrice)
	assert.Equal(t, uint64(0), tx.Gas)
	assert.Nil(t, tx.To)
	assert.Nil(t, tx.Value)
	assert.Nil(t, tx.Data)
	assert.Nil(t, tx.V)
	assert.Nil(t, tx.R)
	assert.Nil(t, tx.S)
	assert.Equal(t, uint64(0), tx.ChainID)
}

func TestNewLegacyTx(t *testing.T) {
	toAddr := fastabi.Address{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a,
		0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x11, 0x12, 0x13, 0x14}

	tx := &LegacyTx{
		Nonce:    1,
		GasPrice: big.NewInt(5e9),
		Gas:      21000,
		To:       (*[20]byte)(&toAddr),
		Value:    big.NewInt(1e18),
		Data:     []byte{0xde, 0xad},
		ChainID:  56,
	}

	hash := tx.SigningHash()
	require.Len(t, hash, 32)

	encoded := tx.Encode()
	require.NotEmpty(t, encoded)
}

func TestLegacyTx_ContractCreation(t *testing.T) {
	tx := &LegacyTx{
		Nonce:    0,
		GasPrice: big.NewInt(5e9),
		Gas:      50000,
		To:       nil,
		Value:    big.NewInt(0),
		Data:     []byte{0x60, 0x60, 0x60, 0x40, 0x52},
		ChainID:  1,
	}

	hash := tx.SigningHash()
	require.Len(t, hash, 32)

	encoded := tx.Encode()
	require.NotEmpty(t, encoded)
}

func TestLegacyTx_SigningHash(t *testing.T) {
	toAddr := fastabi.Address{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a,
		0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x11, 0x12, 0x13, 0x14}

	tx := &LegacyTx{
		Nonce:    0,
		GasPrice: big.NewInt(1e9),
		Gas:      21000,
		To:       (*[20]byte)(&toAddr),
		Value:    big.NewInt(1e18),
		Data:     nil,
		ChainID:  1,
	}

	hash := tx.SigningHash()
	assert.Len(t, hash, 32)

	hash2 := tx.SigningHash()
	assert.Equal(t, hash, hash2)
}

func TestLegacyTx_EncodeNonEmpty(t *testing.T) {
	toAddr := fastabi.Address{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a,
		0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x11, 0x12, 0x13, 0x14}

	tx := &LegacyTx{
		Nonce:    0,
		GasPrice: big.NewInt(1e9),
		Gas:      21000,
		To:       (*[20]byte)(&toAddr),
		Value:    big.NewInt(0),
		Data:     []byte{},
		ChainID:  56,
		V:        big.NewInt(147),
		R:        big.NewInt(1),
		S:        big.NewInt(1),
	}

	encoded := tx.Encode()
	require.NotEmpty(t, encoded)
	assert.Greater(t, len(encoded), 20)
}

func TestEncodeRLPBytes_Empty(t *testing.T) {
	result := encodeRLPBytes([]byte{})
	assert.Equal(t, []byte{0x80}, result)
}

func TestEncodeRLPBytes_SingleByteZero(t *testing.T) {
	result := encodeRLPBytes([]byte{0})
	assert.Equal(t, []byte{0x80}, result)
}

func TestEncodeRLPBytes_SingleByte(t *testing.T) {
	result := encodeRLPBytes([]byte{0x7f})
	assert.Equal(t, []byte{0x7f}, result)
}

func TestEncodeRLPBytes_ShortString(t *testing.T) {
	result := encodeRLPBytes([]byte("dog"))
	assert.Equal(t, []byte{0x83, 0x64, 0x6f, 0x67}, result)
}

func TestEncodeRLPBytes_LongString(t *testing.T) {
	data := make([]byte, 60)
	for i := range data {
		data[i] = byte(i)
	}
	result := encodeRLPBytes(data)
	assert.Equal(t, byte(0xb8), result[0])
	assert.Equal(t, byte(60), result[1])
	assert.Equal(t, data, result[2:])
}

func TestEncodeRLPBytes_VeryLong(t *testing.T) {
	data := make([]byte, 300)
	for i := range data {
		data[i] = byte(i % 256)
	}
	result := encodeRLPBytes(data)
	assert.Equal(t, byte(0xb8+1), result[0])
	assert.Equal(t, byte(1), result[1])
	assert.Equal(t, byte(44), result[2])
}

func TestEncodeRLPList_Empty(t *testing.T) {
	result := encodeRLPList([]any{})
	assert.Equal(t, []byte{0xc0}, result)
}

func TestEncodeRLPList_SingleElement(t *testing.T) {
	result := encodeRLPList([]any{[]byte("dog")})
	assert.Equal(t, []byte{0xc4, 0x83, 0x64, 0x6f, 0x67}, result)
}

func TestEncodeRLPList_MultipleElements(t *testing.T) {
	result := encodeRLPList([]any{[]byte("cat"), []byte("dog")})
	assert.Equal(t, 9, len(result))
	assert.Equal(t, byte(0xc8), result[0])
}

func TestEncodeRLPList_LongList(t *testing.T) {
	elems := make([]any, 60)
	for i := range elems {
		elems[i] = []byte{byte(i)}
	}
	result := encodeRLPList(elems)
	assert.Equal(t, byte(0xf8), result[0])
	assert.Equal(t, byte(60), result[1])
}

func TestEncodeUint64_Zero(t *testing.T) {
	result := encodeUint64(0)
	assert.Equal(t, []byte{0}, result)
}

func TestEncodeUint64_Small(t *testing.T) {
	result := encodeUint64(1)
	assert.Equal(t, []byte{1}, result)
}

func TestEncodeUint64_Large(t *testing.T) {
	result := encodeUint64(0x12345678)
	assert.Equal(t, []byte{0x12, 0x34, 0x56, 0x78}, result)
}

func TestEncodeBigInt_Zero(t *testing.T) {
	result := encodeBigInt(big.NewInt(0))
	assert.Equal(t, []byte{0}, result)
}

func TestEncodeBigInt_Small(t *testing.T) {
	result := encodeBigInt(big.NewInt(42))
	assert.Equal(t, []byte{42}, result)
}

func TestEncodeBigInt_Nil(t *testing.T) {
	result := encodeBigInt(nil)
	assert.Equal(t, []byte{0}, result)
}

func TestEncodeBigEndian(t *testing.T) {
	tests := []struct {
		val      uint64
		expected []byte
	}{
		{0, []byte{0}},
		{1, []byte{1}},
		{255, []byte{255}},
		{256, []byte{1, 0}},
		{0x12345678, []byte{0x12, 0x34, 0x56, 0x78}},
		{0xffffffffffffffff, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}},
	}

	for _, tt := range tests {
		result := encodeBigEndian(tt.val)
		assert.Equal(t, tt.expected, result, "encodeBigEndian(%d)", tt.val)
	}
}

func TestTrimLeadingZeros(t *testing.T) {
	tests := []struct {
		input    []byte
		expected []byte
	}{
		{[]byte{0, 0, 0, 1}, []byte{1}},
		{[]byte{0, 0, 1, 2}, []byte{1, 2}},
		{[]byte{0, 0, 0, 0}, []byte{0}},
		{[]byte{1, 2, 3}, []byte{1, 2, 3}},
		{[]byte{}, []byte{0}},
	}

	for _, tt := range tests {
		result := trimLeadingZeros(tt.input)
		assert.Equal(t, tt.expected, result, "trimLeadingZeros(%v)", tt.input)
	}
}

func TestAppendRLPHeader(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		base     byte
		length   int
		expected []byte
	}{
		{"short", []byte("hello"), 0x80, 5, []byte{0x85, 0x68, 0x65, 0x6c, 0x6c, 0x6f}},
		{"long", make([]byte, 60), 0x80, 60, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := appendRLPHeader(tt.data, tt.base, tt.length)
			if tt.expected != nil {
				assert.Equal(t, tt.expected, result)
			} else {
				assert.Equal(t, byte(0xb8), result[0])
				assert.Equal(t, byte(60), result[1])
			}
		})
	}
}

func TestLegacyTx_FullRoundtrip(t *testing.T) {
	toAddr := fastabi.Address{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a,
		0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x11, 0x12, 0x13, 0x14}

	tx := &LegacyTx{
		Nonce:    7,
		GasPrice: big.NewInt(20e9),
		Gas:      100000,
		To:       (*[20]byte)(&toAddr),
		Value:    big.NewInt(5e17),
		Data:     []byte{0x01, 0x02, 0x03},
		ChainID:  56,
		V:        big.NewInt(147),
	R:        new(big.Int).SetBytes([]byte{0x12, 0x34, 0x56, 0x78, 0x90, 0xab, 0xcd, 0xef, 0x12, 0x34, 0x56, 0x78, 0x90, 0xab, 0xcd, 0xef,
		0x12, 0x34, 0x56, 0x78, 0x90, 0xab, 0xcd, 0xef, 0x12, 0x34, 0x56, 0x78, 0x90, 0xab, 0xcd, 0xef}),
	S:        new(big.Int).SetBytes([]byte{0xde, 0xad, 0xbe, 0xef, 0xca, 0xfe, 0xba, 0xbe, 0xde, 0xad, 0xbe, 0xef, 0xca, 0xfe, 0xba, 0xbe,
		0xde, 0xad, 0xbe, 0xef, 0xca, 0xfe, 0xba, 0xbe, 0xde, 0xad, 0xbe, 0xef, 0xca, 0xfe, 0xba, 0xbe}),
	}

	hash1 := tx.SigningHash()
	hash2 := tx.SigningHash()
	assert.Equal(t, hash1, hash2)

	encoded := tx.Encode()
	require.NotEmpty(t, encoded)

	assert.True(t, encoded[0] >= 0xc0, "RLP list header expected")
}

func TestLegacyTx_ChainIDSpecifics(t *testing.T) {
	toAddr := fastabi.Address{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a,
		0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x11, 0x12, 0x13, 0x14}

	tx1 := &LegacyTx{
		Nonce:    0,
		GasPrice: big.NewInt(1e9),
		Gas:      21000,
		To:       (*[20]byte)(&toAddr),
		Value:    big.NewInt(1e18),
		ChainID:  1,
	}

	tx56 := &LegacyTx{
		Nonce:    0,
		GasPrice: big.NewInt(1e9),
		Gas:      21000,
		To:       (*[20]byte)(&toAddr),
		Value:    big.NewInt(1e18),
		ChainID:  56,
	}

	hash1 := tx1.SigningHash()
	hash56 := tx56.SigningHash()

	assert.NotEqual(t, hash1, hash56, "different chain IDs should produce different signing hashes")
}
