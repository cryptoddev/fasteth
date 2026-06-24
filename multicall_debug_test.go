//go:build integration

package fasteth

import (
	"context"
	"encoding/hex"
	"testing"
	"time"

	"github.com/cryptoddev/fastabi"
)

func TestDirectEthCall(t *testing.T) {
	c := NewClient(testRPCURL, testWSURL)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tokens := []struct {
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

	for _, tok := range tokens {
		addr, _ := fastabi.ParseAddress(tok.addr)

		_, decErr := c.CallContract(ctx, &CallMsg{To: tok.addr, Data: "0x313ce567"}, 0)

		symRaw, symErr := c.CallContract(ctx, &CallMsg{To: tok.addr, Data: "0x95d89b41"}, 0)

		mcCalls := []Call{
			{Target: addr, Signature: "decimals()", OutputTypes: []fastabi.ParamType{fastabi.TUint8()}, AllowFailure: true},
			{Target: addr, Signature: "symbol()", OutputTypes: []fastabi.ParamType{fastabi.TString()}, AllowFailure: true},
		}
		_, mcErr := c.Aggregate3(ctx, mcCalls, 0)

		symOk := symErr == nil
		symStr := ""
		if symOk && len(symRaw) > 0 {
			if d, err := fastabi.Decode([]fastabi.ParamType{fastabi.TString()}, symRaw); err == nil && len(d) > 0 {
				if s, ok := d[0].(string); ok {
					symStr = s
				}
			}
		}

		t.Logf("%-6s decimals_ok=%-5v symbol_ok=%-5v symbol='%s' mc_ok=%-5v",
			tok.name, decErr == nil, symOk, symStr, mcErr == nil)
	}
}

func TestMultiCallReturnDecoding(t *testing.T) {
	c := NewClient(testRPCURL, testWSURL)
	wbnb, _ := fastabi.ParseAddress("0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c")
	usdt, _ := fastabi.ParseAddress("0x55d398326f99059fF775485246999027B3197955")
	selSym := Selector("symbol()")

	calls := []MCCall{
		{Target: wbnb, CallData: selSym, AllowFailure: true},
		{Target: usdt, CallData: selSym, AllowFailure: true},
	}

	t.Log("=== Sequential offsets ===")
	testAggregateCalldata(t, c, BuildAggregateCalldataCustom(calls), "sequential")

	t.Log("=== Zero offsets ===")
	calldataZeroOffsets := BuildAggregateCalldataCustom(calls)
	copy(calldataZeroOffsets[68:68+64], make([]byte, 64))
	testAggregateCalldata(t, c, calldataZeroOffsets, "zero")
}

func testAggregateCalldata(t *testing.T, c *Client, calldata []byte, label string) {
	raw, err := c.CallContract(context.Background(), &CallMsg{
		To:   c.multicallAddr.Hex(),
		Data: "0x" + fastabi.BytesToHex(calldata),
	}, 0)
	if err != nil {
		t.Logf("%s: error: %v", label, err)
		return
	}
	t.Logf("%s: return (%d bytes): %s", label, len(raw), hex.EncodeToString(raw))
	dump := dumpAggregateReturn(raw)
	for i, r := range dump {
		sym := ""
		if len(r.ReturnData) > 0 {
			if d, err := fastabi.Decode([]fastabi.ParamType{fastabi.TString()}, r.ReturnData); err == nil && len(d) > 0 {
				sym, _ = d[0].(string)
			}
		}
		t.Logf("  [%d]: success=%v data=%q", i, r.Success, sym)
	}
}

func dumpAggregateReturn(raw []byte) []Result {
	if len(raw) < 64 {
		return nil
	}
	rdOffset := int(fastabi.ReadUint64At(raw, 32))
	if rdOffset+32 > len(raw) {
		return nil
	}
	arrStart := rdOffset
	numResults := int(fastabi.ReadUint64At(raw, arrStart))
	if numResults == 0 {
		return nil
	}
	results := make([]Result, numResults)
	for i := 0; i < numResults && arrStart+32+(i+1)*32 <= len(raw); i++ {
		elemOfs := int(fastabi.ReadUint64At(raw, arrStart+32+i*32))
		elemStart := arrStart + 32 + elemOfs
		if elemStart+32 > len(raw) {
			continue
		}
		dataLen := int(fastabi.ReadUint64At(raw, elemStart))
		if dataLen == 0 || elemStart+32+dataLen > len(raw) {
			continue
		}
		returnData := make([]byte, dataLen)
		copy(returnData, raw[elemStart+32:elemStart+32+dataLen])
		results[i] = Result{Success: true, ReturnData: returnData}
	}
	return results
}

func TestTryAggregateCustomCalldata(t *testing.T) {
	c := NewClient(testRPCURL, testWSURL)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	wbnb, _ := fastabi.ParseAddress("0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c")
	usdt, _ := fastabi.ParseAddress("0x55d398326f99059fF775485246999027B3197955")
	dummy, _ := fastabi.ParseAddress("0x0000000000000000000000000000000000000001")
	selSym := Selector("symbol()")

	calls := []MCCall{
		{Target: wbnb, CallData: selSym, AllowFailure: true},
		{Target: usdt, CallData: selSym, AllowFailure: true},
		{Target: dummy, CallData: selSym, AllowFailure: true},
	}

	calldata := BuildTryAggregateCalldataCustom(calls)
	raw, err := c.CallContract(ctx, &CallMsg{
		To:   c.multicallAddr.Hex(),
		Data: "0x" + fastabi.BytesToHex(calldata),
	}, 0)
	if err != nil {
		t.Fatalf("tryAggregate error: %v", err)
	}

	t.Logf("tryAggregate raw return (%d bytes): %s", len(raw), hex.EncodeToString(raw))
	t.Logf("tryAggregate selector: %x", tryAggregateSelector[:])

	results := c.decodeTryAggregateReturn(raw)
	t.Logf("decoded %d results", len(results))
	for i, r := range results {
		sym := ""
		if r.Success && len(r.ReturnData) > 0 {
			if d, err := fastabi.Decode([]fastabi.ParamType{fastabi.TString()}, r.ReturnData); err == nil && len(d) > 0 {
				sym, _ = d[0].(string)
			}
		}
		t.Logf("  [%d]: success=%v returnData=%d bytes sym=%q", i, r.Success, len(r.ReturnData), sym)
	}

	if len(results) >= 2 {
		if !results[0].Success || results[1].Success == false {
			sym0 := ""
			sym1 := ""
			if d, _ := fastabi.Decode([]fastabi.ParamType{fastabi.TString()}, results[0].ReturnData); len(d) > 0 { sym0, _ = d[0].(string) }
			if d, _ := fastabi.Decode([]fastabi.ParamType{fastabi.TString()}, results[1].ReturnData); len(d) > 0 { sym1, _ = d[0].(string) }
			if sym0 != "WBNB" {
				t.Errorf("elem 0 symbol: got %q, want WBNB", sym0)
			}
			if sym1 != "USDT" {
				t.Errorf("elem 1 symbol: got %q, want USDT", sym1)
			}
		}
	}
}
