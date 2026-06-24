package fasteth

import (
	"sync"
	"sync/atomic"
	"time"
)

// GasCalculator computes gas costs for EVM transactions.
// Uses legacy gas pricing (not EIP-1559), suitable for BSC and similar chains.
type GasCalculator struct {
	mu           sync.Mutex
	currentPrice atomic.Uint64
	basePrice    uint64
	multiplier   float64

	priceHistory []GasSample
	maxHistory   int
}

type GasSample struct {
	Price     uint64
	Timestamp time.Time
}

type GasEstimate struct {
	GasPrice     uint64
	GasLimit     uint64
	TxCost       uint64
	TxCostNative float64
	TxCostCents  uint64
}

func NewGasCalculator(multiplier float64) *GasCalculator {
	gc := &GasCalculator{
		basePrice:    5e9,
		multiplier:   multiplier,
		priceHistory: make([]GasSample, 0, 100),
		maxHistory:   100,
	}
	gc.currentPrice.Store(5e9)
	return gc
}

func (gc *GasCalculator) UpdatePrice(priceWei uint64) {
	gc.mu.Lock()
	gc.basePrice = priceWei
	gc.priceHistory = append(gc.priceHistory, GasSample{
		Price:     priceWei,
		Timestamp: time.Now(),
	})
	if len(gc.priceHistory) > gc.maxHistory {
		gc.priceHistory = gc.priceHistory[1:]
	}
	gc.mu.Unlock()
	gc.currentPrice.Store(priceWei)
}

func (gc *GasCalculator) GetCurrentPrice() uint64 {
	price := gc.currentPrice.Load()
	return uint64(float64(price) * gc.multiplier)
}

func (gc *GasCalculator) EstimateGasCost(gasLimit uint64, nativePriceCents uint64) GasEstimate {
	gasPrice := gc.GetCurrentPrice()
	txCost := gasLimit * gasPrice

	txCostNative := float64(txCost) / 1e18
	txCostCents := uint64(txCostNative * float64(nativePriceCents))

	return GasEstimate{
		GasPrice:     gasPrice,
		GasLimit:     gasLimit,
		TxCost:       txCost,
		TxCostNative: txCostNative,
		TxCostCents:  txCostCents,
	}
}

// IsProfitable checks if profit after gas costs is positive.
func (gc *GasCalculator) IsProfitable(profitCents uint64, gasLimit uint64, nativePriceCents uint64) bool {
	est := gc.EstimateGasCost(gasLimit, nativePriceCents)
	return profitCents > est.TxCostCents
}

// CalculateNetProfit calculates profit minus gas costs (8x base price for worst-case).
func (gc *GasCalculator) CalculateNetProfit(grossProfitCents, gasLimit uint64, nativePriceCents uint64) int64 {
	gc.mu.Lock()
	conservativeGasPrice := uint64(float64(gc.basePrice) * 8.0)
	gc.mu.Unlock()

	txCost := gasLimit * conservativeGasPrice
	txCostNative := float64(txCost) / 1e18
	txCostCents := uint64(txCostNative * float64(nativePriceCents))
	return int64(grossProfitCents) - int64(txCostCents)
}

// GetRecommendedGasPrice returns a gas price for fast inclusion.
func (gc *GasCalculator) GetRecommendedGasPrice() uint64 {
	price := gc.currentPrice.Load()
	recommended := float64(price) * gc.multiplier * 1.1
	return uint64(recommended)
}
