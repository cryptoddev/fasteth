package fasteth

import (
	"math/big"
	"testing"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testPrivateKey = "0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

func TestNewWalletFromPrivateKey(t *testing.T) {
	w, err := NewWalletFromPrivateKey(testPrivateKey)
	require.NoError(t, err)
	require.NotNil(t, w)
	assert.False(t, w.Address.IsZero())
}

func TestNewWalletFromPrivateKey_NoPrefix(t *testing.T) {
	w, err := NewWalletFromPrivateKey("ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80")
	require.NoError(t, err)
	assert.NotNil(t, w)
}

func TestNewWalletFromPrivateKey_InvalidHex(t *testing.T) {
	_, err := NewWalletFromPrivateKey("invalid")
	require.Error(t, err)
}

func TestNewWalletFromPrivateKey_Empty(t *testing.T) {
	_, err := NewWalletFromPrivateKey("")
	require.Error(t, err)
}

func TestWallet_GetAddress(t *testing.T) {
	w, err := NewWalletFromPrivateKey(testPrivateKey)
	require.NoError(t, err)
	addr := w.GetAddress()
	assert.Equal(t, w.Address, addr)
}

func TestWallet_Sign(t *testing.T) {
	w, err := NewWalletFromPrivateKey(testPrivateKey)
	require.NoError(t, err)

	hash := make([]byte, 32)
	hash[0] = 0x01
	hash[15] = 0xab
	hash[31] = 0xff

	sig, err := w.Sign(hash)
	require.NoError(t, err)
	require.Len(t, sig, 65)
}

func TestWallet_Sign_InvalidHashLen(t *testing.T) {
	w, err := NewWalletFromPrivateKey(testPrivateKey)
	require.NoError(t, err)

	_, err = w.Sign(make([]byte, 16))
	require.Error(t, err)
}

func TestWallet_Sign_NilHash(t *testing.T) {
	w, err := NewWalletFromPrivateKey(testPrivateKey)
	require.NoError(t, err)

	_, err = w.Sign(nil)
	require.Error(t, err)
}

func TestWallet_SignTransaction(t *testing.T) {
	w, err := NewWalletFromPrivateKey(testPrivateKey)
	require.NoError(t, err)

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

	sig, err := w.SignTransaction(tx)
	require.NoError(t, err)
	require.Len(t, sig, 65)
}

func TestWallet_SignTransaction_NilTx(t *testing.T) {
	w, err := NewWalletFromPrivateKey(testPrivateKey)
	require.NoError(t, err)

	_, err = w.SignTransaction(nil)
	require.Error(t, err)
}

func TestWallet_PrivateKeyHex(t *testing.T) {
	w, err := NewWalletFromPrivateKey(testPrivateKey)
	require.NoError(t, err)

	hex := w.PrivateKeyHex()
	assert.NotEmpty(t, hex)
	assert.Len(t, hex, 64)
}
