package fasteth

import (
	"math/big"
)

// LegacyTx represents an Ethereum legacy transaction with EIP-155 replay protection.
type LegacyTx struct {
	Nonce    uint64
	GasPrice *big.Int
	Gas      uint64
	To       *[20]byte
	Value    *big.Int
	Data     []byte

	V *big.Int
	R *big.Int
	S *big.Int

	ChainID uint64
}

// SigningHash returns the keccak256 of the RLP-encoded signing payload
// (without V,R,S but with chainID for EIP-155).
func (tx *LegacyTx) SigningHash() []byte {
	payload := tx.encodeForSigning()
	return keccak256(payload)
}

func (tx *LegacyTx) Encode() []byte {
	var elems []any
	elems = append(elems, encodeUint64(tx.Nonce))
	elems = append(elems, encodeBigInt(tx.GasPrice))
	elems = append(elems, encodeUint64(tx.Gas))

	if tx.To != nil {
		elems = append(elems, tx.To[:])
	} else {
		elems = append(elems, []byte{})
	}

	if tx.Value == nil || tx.Value.Sign() == 0 {
		elems = append(elems, []byte{0})
	} else {
		elems = append(elems, trimLeadingZeros(tx.Value.Bytes()))
	}

	if len(tx.Data) == 0 {
		elems = append(elems, []byte{})
	} else {
		elems = append(elems, tx.Data)
	}

	if tx.V != nil {
		elems = append(elems, encodeBigInt(tx.V))
	} else {
		elems = append(elems, []byte{0})
	}
	if tx.R != nil {
		elems = append(elems, encodeBigInt(tx.R))
	} else {
		elems = append(elems, []byte{0})
	}
	if tx.S != nil {
		elems = append(elems, encodeBigInt(tx.S))
	} else {
		elems = append(elems, []byte{0})
	}

	return encodeRLPList(elems)
}

// encodeForSigning encodes the transaction for signing (no V,R,S, but chainID for EIP-155).
func (tx *LegacyTx) encodeForSigning() []byte {
	var elems []any
	elems = append(elems, encodeUint64(tx.Nonce))
	elems = append(elems, encodeBigInt(tx.GasPrice))
	elems = append(elems, encodeUint64(tx.Gas))

	if tx.To != nil {
		elems = append(elems, tx.To[:])
	} else {
		elems = append(elems, []byte{})
	}

	if tx.Value == nil || tx.Value.Sign() == 0 {
		elems = append(elems, []byte{0})
	} else {
		elems = append(elems, trimLeadingZeros(tx.Value.Bytes()))
	}

	if len(tx.Data) == 0 {
		elems = append(elems, []byte{})
	} else {
		elems = append(elems, tx.Data)
	}

	elems = append(elems, encodeUint64(tx.ChainID))
	elems = append(elems, []byte{})
	elems = append(elems, []byte{})

	return encodeRLPList(elems)
}

func encodeRLPList(elems []any) []byte {
	var raw []byte
	for _, e := range elems {
		raw = append(raw, encodeRLP(e)...)
	}
	totalLen := len(raw)
	return appendRLPHeader(raw, 0xc0, totalLen)
}

type rawRLP []byte

func encodeRLP(elem any) []byte {
	switch v := elem.(type) {
	case []byte:
		return encodeRLPBytes(v)
	case rawRLP:
		return []byte(v)
	default:
		return encodeRLPBytes([]byte{})
	}
}

func encodeRLPBytes(b []byte) []byte {
	if len(b) == 1 && b[0] == 0 {
		return []byte{0x80}
	}
	if len(b) == 0 {
		return []byte{0x80}
	}
	if len(b) == 1 && b[0] < 0x80 {
		return b
	}
	return appendRLPHeader(b, 0x80, len(b))
}

func appendRLPHeader(data []byte, base byte, length int) []byte {
	if length < 56 {
		return append([]byte{base + byte(length)}, data...)
	}
	lenBytes := encodeBigEndian(uint64(length))
	return append(append([]byte{base + 55 + byte(len(lenBytes))}, lenBytes...), data...)
}

func encodeBigEndian(v uint64) []byte {
	if v == 0 {
		return []byte{0}
	}
	var b [8]byte
	for i := 7; i >= 0; i-- {
		b[i] = byte(v)
		v >>= 8
	}
	i := 0
	for i < 7 && b[i] == 0 {
		i++
	}
	return b[i:]
}

func encodeUint64(v uint64) []byte {
	if v == 0 {
		return []byte{0}
	}
	b := make([]byte, 8)
	for i := 7; i >= 0; i-- {
		b[i] = byte(v)
		v >>= 8
	}
	for len(b) > 1 && b[0] == 0 {
		b = b[1:]
	}
	return b
}

func encodeBigInt(v *big.Int) []byte {
	if v == nil || v.Sign() == 0 {
		return []byte{0}
	}
	return trimLeadingZeros(v.Bytes())
}

func trimLeadingZeros(b []byte) []byte {
	if len(b) == 0 {
		return []byte{0}
	}
	i := 0
	for i < len(b)-1 && b[i] == 0 {
		i++
	}
	return b[i:]
}

// AccessTuple represents an EIP-2930 access list entry.
type AccessTuple struct {
	Address     [20]byte
	StorageKeys [][32]byte
}

type AccessList []AccessTuple

// DynamicFeeTx represents an EIP-1559 dynamic fee transaction.
type DynamicFeeTx struct {
	ChainID              uint64
	Nonce                uint64
	MaxPriorityFeePerGas *big.Int
	MaxFeePerGas         *big.Int
	Gas                  uint64
	To                   *[20]byte
	Value                *big.Int
	Data                 []byte
	AccessList           AccessList

	V *big.Int
	R *big.Int
	S *big.Int
}

// SigningHash returns the keccak256 of the EIP-1559 signing payload.
func (tx *DynamicFeeTx) SigningHash() []byte {
	payload := tx.encodeForSigning()
	return keccak256(append([]byte{0x02}, encodeRLPList(payload)...))
}

func (tx *DynamicFeeTx) encodeForSigning() []any {
	var elems []any
	elems = append(elems, encodeUint64(tx.ChainID))
	elems = append(elems, encodeUint64(tx.Nonce))
	elems = append(elems, encodeBigInt(tx.MaxPriorityFeePerGas))
	elems = append(elems, encodeBigInt(tx.MaxFeePerGas))
	elems = append(elems, encodeUint64(tx.Gas))

	if tx.To != nil {
		elems = append(elems, tx.To[:])
	} else {
		elems = append(elems, []byte{})
	}

	if tx.Value == nil || tx.Value.Sign() == 0 {
		elems = append(elems, []byte{0})
	} else {
		elems = append(elems, trimLeadingZeros(tx.Value.Bytes()))
	}

	if len(tx.Data) == 0 {
		elems = append(elems, []byte{})
	} else {
		elems = append(elems, tx.Data)
	}

	elems = append(elems, encodeAccessList(tx.AccessList))
	return elems
}

func (tx *DynamicFeeTx) Encode() []byte {
	elems := tx.encodeForSigning()
	elems = append(elems, encodeBigInt(tx.V))
	elems = append(elems, encodeBigInt(tx.R))
	elems = append(elems, encodeBigInt(tx.S))
	raw := encodeRLPList(elems)
	return append([]byte{0x02}, raw...)
}

func encodeAccessList(al AccessList) rawRLP {
	if len(al) == 0 {
		return rawRLP{0xc0}
	}
	var raw []byte
	for _, entry := range al {
		var keysRaw []byte
		for _, key := range entry.StorageKeys {
			keysRaw = append(keysRaw, encodeRLPBytes(key[:])...)
		}
		keysList := appendRLPHeader(keysRaw, 0xc0, len(keysRaw))
		addrEnc := encodeRLPBytes(entry.Address[:])
		entryRaw := append(addrEnc, keysList...)
		raw = append(raw, appendRLPHeader(entryRaw, 0xc0, len(entryRaw))...)
	}
	return rawRLP(appendRLPHeader(raw, 0xc0, len(raw)))
}
