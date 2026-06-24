package fasteth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewGasCalculator(t *testing.T) {
	gc := NewGasCalculator(1.1)
	require.NotNil(t, gc)
	assert.Equal(t, uint64(5e9), gc.currentPrice.Load())
	assert.Equal(t, 1.1, gc.multiplier)
}

func TestGasCalculator_UpdatePrice(t *testing.T) {
	gc := NewGasCalculator(1.0)
	assert.Equal(t, uint64(5e9), gc.currentPrice.Load())

	gc.UpdatePrice(10e9)
	assert.Equal(t, uint64(10e9), gc.currentPrice.Load())
}

func TestGasCalculator_GetCurrentPrice(t *testing.T) {
	gc := NewGasCalculator(2.0)
	gc.UpdatePrice(10e9)
	assert.Equal(t, uint64(20e9), gc.GetCurrentPrice())
}

func TestGasCalculator_GetCurrentPrice_NoMultiplier(t *testing.T) {
	gc := NewGasCalculator(1.0)
	gc.UpdatePrice(7e9)
	assert.Equal(t, uint64(7e9), gc.GetCurrentPrice())
}

func TestGasCalculator_EstimateGasCost(t *testing.T) {
	gc := NewGasCalculator(1.0)
	gc.UpdatePrice(10e9)

	est := gc.EstimateGasCost(21000, 58000)
	assert.Equal(t, uint64(10e9), est.GasPrice)
	assert.Equal(t, uint64(21000), est.GasLimit)

	expectedWei := uint64(21000) * uint64(10e9)
	assert.Equal(t, expectedWei, est.TxCost)

	expectedNative := float64(expectedWei) / 1e18
	assert.InDelta(t, expectedNative, est.TxCostNative, 0.00001)

	assert.Greater(t, est.TxCostCents, uint64(0))
}

func TestGasCalculator_IsProfitable(t *testing.T) {
	gc := NewGasCalculator(1.0)
	gc.UpdatePrice(10e9)

	assert.True(t, gc.IsProfitable(1000, 21000, 58000))
	assert.False(t, gc.IsProfitable(1, 21000, 58000))
}

func TestGasCalculator_CalculateNetProfit(t *testing.T) {
	gc := NewGasCalculator(1.0)
	gc.UpdatePrice(10e9)

	profit := gc.CalculateNetProfit(100000, 21000, 58000)
	assert.Greater(t, profit, int64(99000))
	assert.Less(t, profit, int64(100000))
}

func TestGasCalculator_GetRecommendedGasPrice(t *testing.T) {
	gc := NewGasCalculator(1.5)
	gc.UpdatePrice(10e9)

	price := gc.GetRecommendedGasPrice()
	assert.Greater(t, price, uint64(10e9))
	assert.Less(t, price, uint64(100e9))
}

func TestGasCalculator_PriceHistory(t *testing.T) {
	gc := NewGasCalculator(1.0)

	for i := 0; i < 50; i++ {
		gc.UpdatePrice(uint64((i + 1) * 1e9))
	}

	assert.Len(t, gc.priceHistory, 50)
	assert.Equal(t, uint64(1e9), gc.priceHistory[0].Price)
	assert.Equal(t, uint64(50e9), gc.priceHistory[49].Price)
}

func TestGasCalculator_PriceHistoryMax(t *testing.T) {
	gc := NewGasCalculator(1.0)

	for i := 0; i < 150; i++ {
		gc.UpdatePrice(uint64(i + 1))
	}

	assert.Len(t, gc.priceHistory, gc.maxHistory)
	assert.Equal(t, uint64(51), gc.priceHistory[0].Price)
}

func TestGasCalculator_ZeroPrice(t *testing.T) {
	gc := NewGasCalculator(1.0)
	gc.UpdatePrice(0)
	assert.Equal(t, uint64(0), gc.currentPrice.Load())
	assert.Equal(t, uint64(0), gc.GetCurrentPrice())
}

func TestGasCalculator_NegativeProfit(t *testing.T) {
	gc := NewGasCalculator(1.0)
	gc.UpdatePrice(10e9)

	profit := gc.CalculateNetProfit(0, 21000, 58000)
	assert.Less(t, profit, int64(0))
}

func TestGasCalculator_HighMultiplier(t *testing.T) {
	gc := NewGasCalculator(100.0)
	gc.UpdatePrice(10e9)
	assert.Equal(t, uint64(1000e9), gc.GetCurrentPrice())
}

func TestGasCalculator_UpdatePricePreservesHistory(t *testing.T) {
	gc := NewGasCalculator(1.0)

	for i := 0; i < 5; i++ {
		gc.UpdatePrice(uint64((i + 1) * 1e9))
	}

	assert.Len(t, gc.priceHistory, 5)
	for _, sample := range gc.priceHistory {
		assert.False(t, sample.Timestamp.IsZero())
		assert.Greater(t, sample.Price, uint64(0))
	}

	for i := 1; i < len(gc.priceHistory); i++ {
		assert.True(t, gc.priceHistory[i].Price > gc.priceHistory[i-1].Price)
	}
}
