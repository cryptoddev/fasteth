package fasteth

import (
	"context"
	"log/slog"
	"math/big"
	"sync/atomic"
	"time"

	"github.com/cryptoddev/fastabi"
)

// PriceOracle fetches token prices in USD from on-chain sources.
// Uses WBNB/USDT pool for BNB price, and stablecoin pegs for stable tokens.
type PriceOracle struct {
	client         *Client
	priceMicro     atomic.Int64
	lastUpdateTime atomic.Int64
	updateInterval time.Duration

	wbnbUsdtPool fastabi.Address
	wbnbAddr     fastabi.Address

	stablecoins map[fastabi.Address]int64
}

var BSCStablecoins = map[string]int64{
	"0x55d398326f99059fF775485246999027B3197955": 1_000_000,
	"0x8AC76a51cc950d9822D68b83fE1Ad97B32Cd580d": 1_000_000,
	"0xe9e7CEA3DedcA5984780Bafc599bD69ADd087D56": 1_000_000,
	"0x1AF3F329e8BE154074D8769D1FFa4eE058B1DBc3": 1_000_000,
	"0x14016E85a25aeb13065688cAFB43044C2ef86784": 1_000_000,
	"0x049d68029688eAbF473097a2fC38ef61633A3C7A": 1_000_000,
	"0x5B6DcF557E2aBE2323c48445E8CC948910d8c2c9": 1_000_000,
}

func NewPriceOracle(client *Client) *PriceOracle {
	wbnbUsdt, _ := fastabi.ParseAddress("0x16b9a82891338f9bA80E2D6970FddA79D1eb0daE")
	wbnb, _ := fastabi.ParseAddress("0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c")

	stables := make(map[fastabi.Address]int64, len(BSCStablecoins))
	for addrStr, price := range BSCStablecoins {
		addr, err := fastabi.ParseAddress(addrStr)
		if err == nil {
			stables[addr] = price
		}
	}

	o := &PriceOracle{
		client:         client,
		updateInterval: 30 * time.Second,
		wbnbUsdtPool:   wbnbUsdt,
		wbnbAddr:       wbnb,
		stablecoins:    stables,
	}
	o.priceMicro.Store(580_000_000)
	o.lastUpdateTime.Store(time.Now().UnixNano())
	return o
}

func (o *PriceOracle) TokenPriceMicro(addr fastabi.Address) int64 {
	if price, ok := o.stablecoins[addr]; ok {
		return price
	}
	if addr == o.wbnbAddr {
		return o.priceMicro.Load()
	}
	return 0
}

func (o *PriceOracle) IsStablecoin(addr fastabi.Address) bool {
	_, ok := o.stablecoins[addr]
	return ok
}

func (o *PriceOracle) Start(ctx context.Context) {
	o.priceMicro.Store(580_000_000)

	if err := o.update(ctx); err != nil {
		slog.Warn("[ORACLE] Initial price fetch failed, using default $580", "err", err)
	}

	go func() {
		ticker := time.NewTicker(o.updateInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := o.update(ctx); err != nil {
					slog.Warn("[ORACLE] Price update failed", "err", err)
				}
			}
		}
	}()
}

func (o *PriceOracle) PriceMicro() int64 {
	return o.priceMicro.Load()
}

func (o *PriceOracle) LastUpdate() time.Time {
	nanos := o.lastUpdateTime.Load()
	if nanos == 0 {
		return time.Now()
	}
	return time.Unix(0, nanos)
}

func (o *PriceOracle) update(ctx context.Context) error {
	calls := []Call{
		BuildCall(o.wbnbUsdtPool, "token0()"),
		BuildCall(o.wbnbUsdtPool, "token1()"),
		BuildCall(o.wbnbUsdtPool, "getReserves()"),
	}

	results, err := o.client.Aggregate3(ctx, calls, 100)
	if err != nil {
		return err
	}
	if len(results) < 3 {
		return nil
	}

	if !results[0].Success || len(results[0].ReturnData) < 32 {
		return nil
	}
	var token0 fastabi.Address
	copy(token0[:], results[0].ReturnData[12:32])

	if !results[1].Success || len(results[1].ReturnData) < 32 {
		return nil
	}
	var token1 fastabi.Address
	copy(token1[:], results[1].ReturnData[12:32])

	if !results[2].Success || len(results[2].ReturnData) < 64 {
		return nil
	}
	reserve0 := fastabi.GetU256()
	reserve1 := fastabi.GetU256()
	reserve0.SetBytes(results[2].ReturnData[:32])
	reserve1.SetBytes(results[2].ReturnData[32:64])

	if reserve0.IsZero() || reserve1.IsZero() {
		return nil
	}

	r0 := reserve0.Inner().ToBig()
	r1 := reserve1.Inner().ToBig()

	var wbnbR, usdtR *big.Int
	if token0 == o.wbnbAddr {
		wbnbR, usdtR = r0, r1
	} else {
		usdtR, wbnbR = r0, r1
	}

	if wbnbR.Sign() == 0 {
		return nil
	}

	priceMicro := new(big.Int).Mul(usdtR, big.NewInt(1_000_000))
	priceMicro.Div(priceMicro, wbnbR)

	p := priceMicro.Int64()
	if p < 100_000_000 || p > 10_000_000_000 {
		slog.Warn("[ORACLE] BNB price out of range, ignoring", "price_usd", float64(p)/1e6)
		return nil
	}

	o.priceMicro.Store(p)
	o.lastUpdateTime.Store(time.Now().UnixNano())
	slog.Debug("[ORACLE] BNB price updated", "price_usd", float64(p)/1e6)
	return nil
}
