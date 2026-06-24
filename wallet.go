package fasteth

import (
	"crypto/ecdsa"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"github.com/cryptoddev/fastabi"
	"github.com/decred/dcrd/dcrec/secp256k1/v4"
)

type Wallet struct {
	privateKey   *ecdsa.PrivateKey
	secp256k1Key *secp256k1.PrivateKey
	publicKey    *ecdsa.PublicKey
	Address      fastabi.Address
}

func NewWalletFromPrivateKey(privateKeyHex string) (*Wallet, error) {
	privateKeyHex = strings.TrimPrefix(privateKeyHex, "0x")

	privateKeyBytes, err := hex.DecodeString(privateKeyHex)
	if err != nil {
		return nil, fmt.Errorf("invalid private key hex: %w", err)
	}

	privateKey, err := toECDSA(privateKeyBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid private key: %w", err)
	}

	secpKey := secp256k1.PrivKeyFromBytes(privateKeyBytes)
	publicKey := privateKey.Public().(*ecdsa.PublicKey)
	address := pubkeyToAddress(secpKey.PubKey())

	return &Wallet{
		privateKey:   privateKey,
		secp256k1Key: secpKey,
		publicKey:    publicKey,
		Address:      address,
	}, nil
}

func (w *Wallet) Sign(hash []byte) ([]byte, error) {
	if len(hash) != 32 {
		return nil, fmt.Errorf("hash must be 32 bytes, got %d", len(hash))
	}
	return sign(hash, w.secp256k1Key), nil
}

// SignTransaction signs an Ethereum legacy transaction with EIP-155 replay protection.
func (w *Wallet) SignTransaction(tx *LegacyTx) ([]byte, error) {
	if tx == nil {
		return nil, fmt.Errorf("nil transaction")
	}

	signingHash := tx.SigningHash()
	sig := sign(signingHash, w.secp256k1Key)

	sig[64] = byte(tx.ChainID*2 + 35 + uint64(sig[64]-27))

	return sig, nil
}

// SignDynamicFeeTx signs an EIP-1559 dynamic fee transaction.
func (w *Wallet) SignDynamicFeeTx(tx *DynamicFeeTx) ([]byte, error) {
	if tx == nil {
		return nil, fmt.Errorf("nil transaction")
	}

	signingHash := tx.SigningHash()
	sig := sign(signingHash, w.secp256k1Key)

	recoveryBit := uint64(sig[64] - 27)
	tx.V = new(big.Int).SetUint64(recoveryBit)
	tx.R = new(big.Int).SetBytes(sig[:32])
	tx.S = new(big.Int).SetBytes(sig[32:64])

	return tx.Encode(), nil
}

func (w *Wallet) PrivateKeyHex() string {
	return hex.EncodeToString(fromECDSA(w.privateKey))
}

func (w *Wallet) GetAddress() fastabi.Address {
	return w.Address
}
