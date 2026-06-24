package fasteth

import (
	"crypto/ecdsa"
	"encoding/hex"
	"fmt"
	"math/big"

	"github.com/cryptoddev/fastabi"
	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	dcrecdsa "github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
	"golang.org/x/crypto/sha3"
)

func toECDSA(d []byte) (*ecdsa.PrivateKey, error) {
	if len(d) != 32 {
		return nil, fmt.Errorf("invalid private key length: %d, expected 32", len(d))
	}

	privKey := secp256k1.PrivKeyFromBytes(d)

	pub := privKey.PubKey()
	x := new(big.Int).SetBytes(pub.SerializeUncompressed()[1:33])
	y := new(big.Int).SetBytes(pub.SerializeUncompressed()[33:65])

	ecdsaKey := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: secp256k1.S256(),
			X:     x,
			Y:     y,
		},
		D: new(big.Int).SetBytes(d),
	}
	return ecdsaKey, nil
}

func fromECDSA(priv *ecdsa.PrivateKey) []byte {
	if priv == nil {
		return nil
	}
	b := priv.D.Bytes()
	if len(b) < 32 {
		padded := make([]byte, 32)
		copy(padded[32-len(b):], b)
		return padded
	}
	return b
}

func pubkeyToAddress(pub *secp256k1.PublicKey) fastabi.Address {
	pubBytes := pub.SerializeUncompressed()
	hash := keccak256(pubBytes[1:])
	var addr fastabi.Address
	copy(addr[:], hash[12:])
	return addr
}

func sign(hash []byte, privKey *secp256k1.PrivateKey) []byte {
	sig := dcrecdsa.SignCompact(privKey, hash, false)
	result := make([]byte, 65)
	copy(result[:32], sig[1:33])
	copy(result[32:64], sig[33:65])
	result[64] = sig[0]
	return result
}

func keccak256(data ...[]byte) []byte {
	d := sha3.NewLegacyKeccak256()
	for _, b := range data {
		d.Write(b)
	}
	return d.Sum(nil)
}

func hexToECDSA(hexkey string) (*ecdsa.PrivateKey, error) {
	b, err := hex.DecodeString(hexkey)
	if err != nil {
		return nil, fmt.Errorf("invalid hex: %w", err)
	}
	return toECDSA(b)
}

func s256() *secp256k1.KoblitzCurve {
	return secp256k1.S256()
}
