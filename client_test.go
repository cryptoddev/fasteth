package fasteth

import (
	"testing"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseUint256_Zero(t *testing.T) {
	u, err := fastabi.NewU256FromHex("0x0")
	require.NoError(t, err)
	require.NotNil(t, u)
	assert.Equal(t, uint64(0), u.Uint64())
	fastabi.PutU256(u)
}

func TestParseUint256_Empty(t *testing.T) {
	u, err := fastabi.NewU256FromHex("0x0")
	require.NoError(t, err)
	require.NotNil(t, u)
	assert.Equal(t, uint64(0), u.Uint64())
	fastabi.PutU256(u)
}

func TestParseUint256_SmallValue(t *testing.T) {
	u, err := fastabi.NewU256FromHex("0x5f5e100")
	require.NoError(t, err)
	require.NotNil(t, u)
	assert.Equal(t, uint64(100_000_000), u.Uint64())
	fastabi.PutU256(u)
}

func TestParseUint256_GasPrice(t *testing.T) {
	u, err := fastabi.NewU256FromHex("0x12A05F200")
	require.NoError(t, err)
	assert.Equal(t, uint64(5_000_000_000), u.Uint64())
	fastabi.PutU256(u)
}

func TestParseUint256_NoPrefix(t *testing.T) {
	u, err := fastabi.NewU256FromHex("0x12A05F200")
	require.NoError(t, err)
	assert.Equal(t, uint64(5_000_000_000), u.Uint64())
	fastabi.PutU256(u)
}

func TestParseUint256_Invalid(t *testing.T) {
	_, err := fastabi.NewU256FromHex("0xGGGG")
	assert.Error(t, err)
}

func TestParseHexUint64(t *testing.T) {
	tests := []struct {
		input    string
		expected uint64
	}{
		{"0x0", 0},
		{"0x1", 1},
		{"0xff", 255},
		{"0x100", 256},
		{"0xffffffffffffffff", ^uint64(0)},
		{"", 0},
	}
	for _, tt := range tests {
		got, err := fastabi.ParseHexUint64(tt.input)
		require.NoError(t, err, "input: %s", tt.input)
		assert.Equal(t, tt.expected, got, "input: %s", tt.input)
	}
}

func TestParseHexUint64_Invalid(t *testing.T) {
	_, err := fastabi.ParseHexUint64("0xGG")
	assert.Error(t, err)
}

func TestHexToBytes(t *testing.T) {
	b, err := fastabi.HexToBytes("0xdeadbeef")
	require.NoError(t, err)
	assert.Equal(t, []byte{0xde, 0xad, 0xbe, 0xef}, b)
}

func TestHexToBytes_OddLength(t *testing.T) {
	b, err := fastabi.HexToBytes("0x1")
	require.NoError(t, err)
	assert.Equal(t, []byte{0x01}, b)
}

func TestBytesToHex(t *testing.T) {
	s := fastabi.BytesToHex([]byte{0xde, 0xad, 0xbe, 0xef})
	assert.Equal(t, "deadbeef", s)
}

func TestNewClient_DoesNotPanic(t *testing.T) {
	c := NewClient("http://localhost:8545", "ws://localhost:8546")
	require.NotNil(t, c)
	assert.Equal(t, "http://localhost:8545", c.rpcURL)
	assert.Equal(t, "ws://localhost:8546", c.wsURL)
}

func TestNewClient_WithOptions(t *testing.T) {
	c := NewClient("http://localhost:8545", "", WithMaxConns(50))
	assert.Equal(t, 50, c.maxConns)
}

func TestWithPrivateKey_Panics(t *testing.T) {
	assert.Panics(t, func() {
		NewClient("http://localhost:8545", "", WithPrivateKey("invalid"))
	})
}
