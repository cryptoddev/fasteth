package fasteth

import (
	"math/big"
	"testing"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDynamicFeeTx_DefaultValues(t *testing.T) {
	tx := &DynamicFeeTx{}
	assert.Equal(t, uint64(0), tx.ChainID)
	assert.Equal(t, uint64(0), tx.Nonce)
	assert.Nil(t, tx.MaxPriorityFeePerGas)
	assert.Nil(t, tx.MaxFeePerGas)
	assert.Equal(t, uint64(0), tx.Gas)
	assert.Nil(t, tx.To)
	assert.Nil(t, tx.Value)
	assert.Nil(t, tx.Data)
	assert.Nil(t, tx.V)
	assert.Nil(t, tx.R)
	assert.Nil(t, tx.S)
}

func TestDynamicFeeTx_SigningHash(t *testing.T) {
	toAddr := fastabi.Address{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a,
		0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x11, 0x12, 0x13, 0x14}

	tx := &DynamicFeeTx{
		ChainID:              56,
		Nonce:                1,
		MaxPriorityFeePerGas: big.NewInt(1e9),
		MaxFeePerGas:         big.NewInt(20e9),
		Gas:                  21000,
		To:                   (*[20]byte)(&toAddr),
		Value:                big.NewInt(1e18),
		Data:                 []byte{0xde, 0xad},
	}

	hash := tx.SigningHash()
	require.Len(t, hash, 32)

	hash2 := tx.SigningHash()
	assert.Equal(t, hash, hash2)

	tx2 := *tx
	tx2.ChainID = 1
	hash3 := tx2.SigningHash()
	assert.NotEqual(t, hash, hash3)
}

func TestDynamicFeeTx_SigningHash_ContractCreation(t *testing.T) {
	tx := &DynamicFeeTx{
		ChainID:              1,
		Nonce:                0,
		MaxPriorityFeePerGas: big.NewInt(1e9),
		MaxFeePerGas:         big.NewInt(20e9),
		Gas:                  50000,
		To:                   nil,
		Value:                big.NewInt(0),
		Data:                 []byte{0x60, 0x60, 0x60, 0x40, 0x52},
	}

	hash := tx.SigningHash()
	require.Len(t, hash, 32)
}

func TestDynamicFeeTx_Encode(t *testing.T) {
	toAddr := fastabi.Address{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a,
		0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x11, 0x12, 0x13, 0x14}

	tx := &DynamicFeeTx{
		ChainID:              56,
		Nonce:                1,
		MaxPriorityFeePerGas: big.NewInt(1e9),
		MaxFeePerGas:         big.NewInt(20e9),
		Gas:                  21000,
		To:                   (*[20]byte)(&toAddr),
		Value:                big.NewInt(1e18),
		Data:                 []byte{0xde, 0xad},
		V:                    big.NewInt(0),
		R:                    big.NewInt(1),
		S:                    big.NewInt(1),
	}

	encoded := tx.Encode()
	require.NotEmpty(t, encoded)
	assert.Equal(t, byte(0x02), encoded[0], "EIP-1559 prefix byte")

	require.Greater(t, len(encoded), 30)
}

func TestDynamicFeeTx_Encode_EmptyAccessList(t *testing.T) {
	encodedLow := encodeAccessList(nil)
	encodedEmpty := encodeAccessList(AccessList{})
	assert.Equal(t, rawRLP{0xc0}, encodedLow)
	assert.Equal(t, rawRLP{0xc0}, encodedEmpty)
}

func TestDynamicFeeTx_Encode_WithAccessList(t *testing.T) {
	var addr [20]byte
	addr[19] = 0x01
	var key [32]byte
	key[31] = 0xff

	al := AccessList{
		{Address: addr, StorageKeys: [][32]byte{key}},
	}

	encoded := encodeAccessList(al)
	require.NotEmpty(t, encoded)

	assert.True(t, encoded[0] >= 0xc0, "RLP list header expected")
}

func TestWallet_SignDynamicFeeTx(t *testing.T) {
	w, err := NewWalletFromPrivateKey("ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80")
	require.NoError(t, err)

	toAddr := fastabi.Address{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a,
		0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0x11, 0x12, 0x13, 0x14}

	tx := &DynamicFeeTx{
		ChainID:              56,
		Nonce:                0,
		MaxPriorityFeePerGas: big.NewInt(1e9),
		MaxFeePerGas:         big.NewInt(20e9),
		Gas:                  21000,
		To:                   (*[20]byte)(&toAddr),
		Value:                big.NewInt(1e18),
		Data:                 []byte{},
	}

	sig, err := w.SignDynamicFeeTx(tx)
	require.NoError(t, err)
	require.NotNil(t, sig)
	assert.Equal(t, byte(0x02), sig[0])

	assert.True(t, tx.V.Uint64() == 0 || tx.V.Uint64() == 1, "V should be yParity (0 or 1)")
	assert.NotNil(t, tx.R)
	assert.NotNil(t, tx.S)
	assert.True(t, tx.R.Sign() > 0, "R should be positive")
	assert.True(t, tx.S.Sign() > 0, "S should be positive")
}

func TestWallet_SignDynamicFeeTx_NilTx(t *testing.T) {
	w, err := NewWalletFromPrivateKey("ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80")
	require.NoError(t, err)

	_, err = w.SignDynamicFeeTx(nil)
	assert.Error(t, err)
}

func TestDynamicFeeTx_ZeroValues(t *testing.T) {
	tx := &DynamicFeeTx{
		ChainID: 56,
		Nonce:   0,
		Gas:     21000,
		To:      nil,
		Value:   nil,
		Data:    nil,
		V:       big.NewInt(0),
		R:       big.NewInt(0),
		S:       big.NewInt(0),
	}

	hash := tx.SigningHash()
	require.Len(t, hash, 32)

	encoded := tx.Encode()
	require.NotEmpty(t, encoded)
	assert.Equal(t, byte(0x02), encoded[0])
}

func TestClient_SignDynamicFeeTx_NoWallet(t *testing.T) {
	c := &Client{}
	_, err := c.SignDynamicFeeTx(&DynamicFeeTx{})
	assert.Error(t, err)
}
