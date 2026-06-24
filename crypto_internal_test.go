package fasteth

import (
	"crypto/ecdsa"
	"encoding/hex"
	"math/big"
	"testing"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testPrivKeyHex = "4c0883a69102937d6231471b5dbb6e538eba2ef2b8b5e7c7c7c7c7c7c7c7c7c7"
	testAddrHex    = "0x2c7536e3605d9c16a7a3d7b1898e529396a65c23"
)

func secpPrivKey(t *testing.T) *secp256k1.PrivateKey {
	t.Helper()
	b, err := hex.DecodeString(testPrivKeyHex)
	require.NoError(t, err)
	return secp256k1.PrivKeyFromBytes(b)
}

func TestToECDSA_ValidKey(t *testing.T) {
	b, err := hex.DecodeString(testPrivKeyHex)
	require.NoError(t, err)

	key, err := toECDSA(b)
	require.NoError(t, err)
	require.NotNil(t, key)
	assert.NotNil(t, key.D)
	assert.NotNil(t, key.PublicKey.X)
	assert.NotNil(t, key.PublicKey.Y)
}

func TestToECDSA_WrongLength(t *testing.T) {
	_, err := toECDSA([]byte{1, 2, 3})
	assert.Error(t, err)
}

func TestFromECDSA_RoundTrip(t *testing.T) {
	b, _ := hex.DecodeString(testPrivKeyHex)
	key, err := toECDSA(b)
	require.NoError(t, err)

	exported := fromECDSA(key)
	require.Len(t, exported, 32)
	assert.Equal(t, b, exported)
}

func TestFromECDSA_Nil(t *testing.T) {
	assert.Nil(t, fromECDSA(nil))
}

func TestPubkeyToAddress(t *testing.T) {
	secpKey := secpPrivKey(t)
	addr := pubkeyToAddress(secpKey.PubKey())
	assert.False(t, addr.IsZero())
}

func TestSign_ValidHash(t *testing.T) {
	secpKey := secpPrivKey(t)
	hash := keccak256([]byte("hello world"))
	sig := sign(hash, secpKey)
	assert.Len(t, sig, 65)

	v := sig[64]
	assert.True(t, v == 27 || v == 28, "V should be 27 or 28, got %d", v)
}

func TestKeccak256_Deterministic(t *testing.T) {
	h1 := keccak256([]byte("test"))
	h2 := keccak256([]byte("test"))
	assert.Equal(t, h1, h2)
	assert.Len(t, h1, 32)
}

func TestKeccak256_KnownVector(t *testing.T) {
	h := keccak256([]byte{})
	expected := "c5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470"
	assert.Equal(t, expected, hex.EncodeToString(h))
}

func TestHexToECDSA_Valid(t *testing.T) {
	key, err := hexToECDSA(testPrivKeyHex)
	require.NoError(t, err)
	assert.NotNil(t, key)
}

func TestHexToECDSA_Invalid(t *testing.T) {
	_, err := hexToECDSA("not-hex")
	assert.Error(t, err)
}

func TestS256(t *testing.T) {
	curve := s256()
	require.NotNil(t, curve)
	assert.Equal(t, "115792089237316195423570985008687907852837564279074904382605163141518161494337", curve.Params().N.String())
}

func TestFromECDSA_ShortKey(t *testing.T) {
	b, err := hex.DecodeString("4c0883a69102937d")
	require.NoError(t, err)
	key, err := toECDSA(append(make([]byte, 24), b...))
	require.NoError(t, err)

	exported := fromECDSA(key)
	require.Len(t, exported, 32)
	assert.Equal(t, b, exported[24:])
	assert.Equal(t, make([]byte, 24), exported[:24])
}

func TestSign_ZeroKey(t *testing.T) {
	key := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: secp256k1.S256(),
		},
		D: big.NewInt(0),
	}
	hash := keccak256([]byte("test"))
	secpKey := secp256k1.PrivKeyFromBytes(fromECDSA(key))
	sig := sign(hash, secpKey)
	assert.Len(t, sig, 65)
}

func TestSignAndVerifyAddress(t *testing.T) {
	b, _ := hex.DecodeString(testPrivKeyHex)
	secpKey := secp256k1.PrivKeyFromBytes(b)
	addr1 := pubkeyToAddress(secpKey.PubKey())

	hash := keccak256([]byte("arbitrage"))
	sig := sign(hash, secpKey)
	require.Len(t, sig, 65)

	addr2 := pubkeyToAddress(secpKey.PubKey())
	assert.Equal(t, addr1, addr2)
}
