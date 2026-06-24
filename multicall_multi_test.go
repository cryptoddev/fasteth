//go:build integration

package fasteth

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cryptoddev/fastabi"
)

var multiTestTokens = []struct {
	name string
	addr string
}{
	{"WBNB", "0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c"},
	{"USDT", "0x55d398326f99059fF775485246999027B3197955"},
	{"CAKE", "0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82"},
	{"BUSD", "0xe9e7CEA3DedcA5984780Bafc599bD69ADd087D56"},
	{"BTCB", "0x7130d2A12B9BCbFAe4f2634d864A1Ee1Ce3Ead9c"},
	{"XRP", "0x1D2F0da169ceB9fC7B3144628dB156f3F6c60dBE"},
	{"ADA", "0x3EE2200Efb3400fAbB9AacF31297cBdD1d435D47"},
	{"DOGE", "0xbA2aE424d960c26247Dd6c32edC70B295c744C43"},
	{"MATIC", "0xCC42724C6683B7E57334c4E856f4c9965ED682bD"},
	{"DOT", "0x7083609fCE4d1d8Dc0C979AAb8c869Ea2C873402"},
}

func TestMultiCallTokenSymbols(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	calls := make([]Call, len(multiTestTokens))
	for i, tok := range multiTestTokens {
		addr, _ := fastabi.ParseAddress(tok.addr)
		call := BuildCall(addr, "symbol()")
		call.OutputTypes = []fastabi.ParamType{fastabi.TString()}
		calls[i] = call
	}

	results, err := client.Aggregate3(ctx, calls, 0)
	if err != nil {
		t.Fatalf("Aggregate3 error: %v", err)
	}

	if len(results) != len(multiTestTokens) {
		t.Fatalf("expected %d results, got %d", len(multiTestTokens), len(results))
	}

	for i, r := range results {
		if !r.Success {
			t.Errorf("[%d] %s: call failed", i, multiTestTokens[i].name)
			continue
		}
		decoded, err := fastabi.Decode([]fastabi.ParamType{fastabi.TString()}, r.ReturnData)
		if err != nil {
			t.Errorf("[%d] %s: decode error: %v", i, multiTestTokens[i].name, err)
			continue
		}
		sym, _ := decoded[0].(string)
		if !strings.EqualFold(sym, multiTestTokens[i].name) {
			t.Errorf("[%d] %s: got symbol %q, want %q", i, multiTestTokens[i].name, sym, multiTestTokens[i].name)
		} else {
			t.Logf("[%d] %s: symbol=%q OK", i, multiTestTokens[i].name, sym)
		}
	}
}

func TestMultiCallDecimals(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	calls := make([]Call, len(multiTestTokens))
	for i, tok := range multiTestTokens {
		addr, _ := fastabi.ParseAddress(tok.addr)
		call := BuildCall(addr, "decimals()")
		call.OutputTypes = []fastabi.ParamType{fastabi.TUint8()}
		calls[i] = call
	}

	results, err := client.Aggregate3(ctx, calls, 0)
	if err != nil {
		t.Fatalf("Aggregate3 error: %v", err)
	}

	if len(results) != len(multiTestTokens) {
		t.Fatalf("expected %d results, got %d", len(multiTestTokens), len(results))
	}

	for i, r := range results {
		if !r.Success {
			t.Errorf("[%d] %s: call failed", i, multiTestTokens[i].name)
			continue
		}
		decoded, err := fastabi.Decode([]fastabi.ParamType{fastabi.TUint8()}, r.ReturnData)
		if err != nil {
			t.Errorf("[%d] %s: decode error: %v", i, multiTestTokens[i].name, err)
			continue
		}
		dec := decoded[0].(uint64)
		t.Logf("[%d] %s: decimals=%d OK", i, multiTestTokens[i].name, dec)
	}
}

func TestMultiCallMixedBatch(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	testTokens := multiTestTokens[:5]
	calls := make([]Call, 0, len(testTokens)*2)

	for _, tok := range testTokens {
		addr, _ := fastabi.ParseAddress(tok.addr)
		symCall := BuildCall(addr, "symbol()")
		symCall.OutputTypes = []fastabi.ParamType{fastabi.TString()}
		decCall := BuildCall(addr, "decimals()")
		decCall.OutputTypes = []fastabi.ParamType{fastabi.TUint8()}
		calls = append(calls, symCall, decCall)
	}

	results, err := client.Aggregate3(ctx, calls, 0)
	if err != nil {
		t.Fatalf("Aggregate3 error: %v", err)
	}

	if len(results) != len(calls) {
		t.Fatalf("expected %d results, got %d", len(calls), len(results))
	}

	for i, r := range results {
		tokIdx := i / 2
		field := []string{"symbol", "decimals"}[i%2]
		if !r.Success {
			t.Errorf("[%d] %s.%s: call failed", tokIdx, testTokens[tokIdx].name, field)
			continue
		}
		t.Logf("[%d] %s.%s: %d bytes OK", tokIdx, testTokens[tokIdx].name, field, len(r.ReturnData))
	}
}

func TestMultiCallTryAggregate10Pools(t *testing.T) {
	client := NewClient(testRPCURL, testWSURL)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	calls := make([]MCCall, len(multiTestTokens))
	for i, tok := range multiTestTokens {
		addr, _ := fastabi.ParseAddress(tok.addr)
		calls[i] = MCCall{
			Target:       addr,
			CallData:     Selector("symbol()"),
			AllowFailure: true,
		}
	}

	calldata := BuildTryAggregateCalldataCustom(calls)
	raw, err := client.CallContract(ctx, &CallMsg{
		To:   client.multicallAddr.Hex(),
		Data: "0x" + fastabi.BytesToHex(calldata),
	}, 0)
	if err != nil {
		t.Fatalf("tryAggregate error: %v", err)
	}

	results := client.decodeTryAggregateReturn(raw)
	if len(results) != len(multiTestTokens) {
		t.Fatalf("expected %d results, got %d", len(multiTestTokens), len(results))
	}

	for i, r := range results {
		if !r.Success {
			t.Errorf("[%d] %s: call failed", i, multiTestTokens[i].name)
			continue
		}
		decoded, err := fastabi.Decode([]fastabi.ParamType{fastabi.TString()}, r.ReturnData)
		if err != nil {
			t.Errorf("[%d] %s: decode error: %v", i, multiTestTokens[i].name, err)
			continue
		}
		sym, _ := decoded[0].(string)
		if !strings.EqualFold(sym, multiTestTokens[i].name) {
			t.Errorf("[%d] %s: got symbol %q, want %q", i, multiTestTokens[i].name, sym, multiTestTokens[i].name)
		} else {
			t.Logf("[%d] %s: symbol=%q OK", i, multiTestTokens[i].name, sym)
		}
	}
}
