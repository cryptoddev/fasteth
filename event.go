package fasteth

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"github.com/cryptoddev/fastabi"
)

type EventParam struct {
	Name    string
	Type    fastabi.ParamType
	Indexed bool
}

type EventDecoder struct {
	Signature string
	Topic0    [32]byte
	Inputs    []EventParam
}

func ParseEvent(sig string) (*EventDecoder, error) {
	sig = strings.TrimSpace(sig)
	paren := strings.Index(sig, "(")
	if paren < 0 {
		return nil, fmt.Errorf("event: missing opening parenthesis")
	}
	name := strings.TrimSpace(sig[:paren])
	if name == "" {
		return nil, fmt.Errorf("event: empty name")
	}

	depth := 0
	end := -1
	for i := paren; i < len(sig); i++ {
		switch sig[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
				goto found
			}
		}
	}
found:
	if end < 0 {
		return nil, fmt.Errorf("event: unmatched parenthesis")
	}

	inputStr := sig[paren+1 : end]
	params, err := parseEventParams(inputStr)
	if err != nil {
		return nil, fmt.Errorf("event %s: %w", name, err)
	}

	var types []string
	for _, p := range params {
		types = append(types, p.Type.Signature())
	}
	canonical := name + "(" + strings.Join(types, ",") + ")"
	topic0, err := fastabi.DecodeSignature(canonical)
	if err != nil {
		return nil, fmt.Errorf("event %s: %w", name, err)
	}

	return &EventDecoder{
		Signature: canonical,
		Topic0:    topic0,
		Inputs:    params,
	}, nil
}

func parseEventParams(s string) ([]EventParam, error) {
	if s == "" {
		return nil, nil
	}
	parts := splitEventParts(s)
	var params []EventParam
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p, err := parseEventParam(part)
		if err != nil {
			return nil, err
		}
		params = append(params, p)
	}
	return params, nil
}

func splitEventParts(s string) []string {
	var parts []string
	var buf []byte
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			depth++
			buf = append(buf, s[i])
		case ')', ']':
			depth--
			buf = append(buf, s[i])
		case ',':
			if depth == 0 {
				parts = append(parts, string(buf))
				buf = nil
			} else {
				buf = append(buf, s[i])
			}
		default:
			buf = append(buf, s[i])
		}
	}
	if len(buf) > 0 {
		parts = append(parts, string(buf))
	}
	return parts
}

func parseEventParam(s string) (EventParam, error) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return EventParam{}, fmt.Errorf("empty parameter")
	}

	paramType, err := fastabi.ParseType(fields[0])
	if err != nil {
		return EventParam{}, fmt.Errorf("invalid type %q: %w", fields[0], err)
	}

	ep := EventParam{Type: paramType}
	for i := 1; i < len(fields); i++ {
		if fields[i] == "indexed" {
			ep.Indexed = true
		} else {
			ep.Name = fields[i]
		}
	}
	return ep, nil
}

// Decode decodes a log entry into a map of parameter names to values.
func (d *EventDecoder) Decode(log Log) (map[string]any, error) {
	if len(log.Topics) == 0 {
		return nil, fmt.Errorf("log has no topics")
	}

	topic0Bytes, err := hex.DecodeString(strings.TrimPrefix(log.Topics[0], "0x"))
	if err != nil {
		return nil, fmt.Errorf("decode topic0: %w", err)
	}
	var topic0 [32]byte
	copy(topic0[:], topic0Bytes)
	if topic0 != d.Topic0 {
		return nil, fmt.Errorf("topic0 mismatch: expected %x, got %x", d.Topic0, topic0)
	}

	result := make(map[string]any)

	topicIdx := 1
	for _, param := range d.Inputs {
		if !param.Indexed {
			continue
		}
		if topicIdx >= len(log.Topics) {
			return nil, fmt.Errorf("missing topic for indexed param %s", param.Name)
		}
		topicHex := strings.TrimPrefix(log.Topics[topicIdx], "0x")
		topicBytes, err := hex.DecodeString(topicHex)
		if err != nil {
			return nil, fmt.Errorf("decode topic %d: %w", topicIdx, err)
		}
		val, err := decodeIndexedParam(param.Type, topicBytes)
		if err != nil {
			return nil, fmt.Errorf("param %s: %w", param.Name, err)
		}
		key := paramKey(param)
		result[key] = val
		topicIdx++
	}

	var nonIndexedTypes []fastabi.ParamType
	var nonIndexedKeys []string
	for _, param := range d.Inputs {
		if param.Indexed {
			continue
		}
		nonIndexedTypes = append(nonIndexedTypes, param.Type)
		nonIndexedKeys = append(nonIndexedKeys, paramKey(param))
	}

	if len(nonIndexedTypes) > 0 {
		dataHex := strings.TrimPrefix(log.Data, "0x")
		data, err := hex.DecodeString(dataHex)
		if err != nil {
			return nil, fmt.Errorf("decode data: %w", err)
		}
		decoded, err := fastabi.Decode(nonIndexedTypes, data)
		if err != nil {
			return nil, fmt.Errorf("decode data: %w", err)
		}
		for i, val := range decoded {
			result[nonIndexedKeys[i]] = val
		}
	}

	return result, nil
}

func paramKey(p EventParam) string {
	if p.Name != "" {
		return p.Name
	}
	return p.Type.Signature()
}

func decodeIndexedParam(t fastabi.ParamType, topic []byte) (any, error) {
	if len(topic) < 32 {
		padded := make([]byte, 32)
		copy(padded[32-len(topic):], topic)
		topic = padded
	}
	switch t.Kind {
	case fastabi.KindAddress:
		var addr fastabi.Address
		copy(addr[:], topic[12:])
		return addr, nil
	case fastabi.KindBool:
		return topic[31] == 1, nil
	case fastabi.KindUint256, fastabi.KindUint128:
		return fastabi.NewU256FromBig(new(big.Int).SetBytes(topic)), nil
	case fastabi.KindUint64, fastabi.KindUint32, fastabi.KindUint24, fastabi.KindUint16, fastabi.KindUint8:
		return new(big.Int).SetBytes(topic).Uint64(), nil
	case fastabi.KindInt256, fastabi.KindInt128:
		v := new(big.Int).SetBytes(topic)
		if len(topic) == 32 && topic[0] >= 0x80 {
			v.Sub(v, new(big.Int).Lsh(big.NewInt(1), 256))
		}
		return v, nil
	case fastabi.KindInt64, fastabi.KindInt32, fastabi.KindInt24, fastabi.KindInt16, fastabi.KindInt8:
		v := new(big.Int).SetBytes(topic)
		if len(topic) == 32 && topic[0] >= 0x80 {
			v.Sub(v, new(big.Int).Lsh(big.NewInt(1), 256))
		}
		return v, nil
	case fastabi.KindBytes32:
		var b [32]byte
		copy(b[:], topic)
		return b, nil
	default:
		var h [32]byte
		copy(h[:], topic)
		return h, nil
	}
}
