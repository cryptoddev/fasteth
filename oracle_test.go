package fasteth

import (
	"testing"

	"github.com/cryptoddev/fastabi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewPriceOracle(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	o := NewPriceOracle(c)
	require.NotNil(t, o)
	assert.NotNil(t, o.client)
	assert.Equal(t, int64(580_000_000), o.PriceMicro())
}

func TestPriceOracle_DefaultPrice(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	o := NewPriceOracle(c)
	assert.Equal(t, int64(580_000_000), o.priceMicro.Load())
}

func TestPriceOracle_StablecoinPrices(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	o := NewPriceOracle(c)

	usdt, err := fastabi.ParseAddress("0x55d398326f99059fF775485246999027B3197955")
	require.NoError(t, err)
	assert.Equal(t, int64(1_000_000), o.TokenPriceMicro(usdt))
}

func TestPriceOracle_StablecoinIsStablecoin(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	o := NewPriceOracle(c)

	usdt, _ := fastabi.ParseAddress("0x55d398326f99059fF775485246999027B3197955")
	assert.True(t, o.IsStablecoin(usdt))
}

func TestPriceOracle_NonStablecoinIsNotStablecoin(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	o := NewPriceOracle(c)

	randomAddr, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	assert.False(t, o.IsStablecoin(randomAddr))
}

func TestPriceOracle_ZeroAddressIsNotStablecoin(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	o := NewPriceOracle(c)

	assert.False(t, o.IsStablecoin(fastabi.Address{}))
}

func TestPriceOracle_StablecoinSet(t *testing.T) {
	assert.Equal(t, 7, len(BSCStablecoins))

	expectedStables := []string{
		"0x55d398326f99059fF775485246999027B3197955",
		"0x8AC76a51cc950d9822D68b83fE1Ad97B32Cd580d",
		"0xe9e7CEA3DedcA5984780Bafc599bD69ADd087D56",
		"0x1AF3F329e8BE154074D8769D1FFa4eE058B1DBc3",
		"0x14016E85a25aeb13065688cAFB43044C2ef86784",
		"0x049d68029688eAbF473097a2fC38ef61633A3C7A",
		"0x5B6DcF557E2aBE2323c48445E8CC948910d8c2c9",
	}

	for _, s := range expectedStables {
		_, ok := BSCStablecoins[s]
		assert.True(t, ok, "missing stablecoin: %s", s)
	}
}

func TestPriceOracle_TokenPriceMicro_UnknownToken(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	o := NewPriceOracle(c)

	unknown, _ := fastabi.ParseAddress("0x1234567890123456789012345678901234567890")
	assert.Equal(t, int64(0), o.TokenPriceMicro(unknown))
}

func TestPriceOracle_TokenPriceMicro_WBNB(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	o := NewPriceOracle(c)

	wbnb, _ := fastabi.ParseAddress("0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c")
	assert.Equal(t, int64(580_000_000), o.TokenPriceMicro(wbnb))
}

func TestPriceOracle_PriceMicro_Initial(t *testing.T) {
	c := NewClient("http://localhost:8545", "")
	o := NewPriceOracle(c)
	assert.Equal(t, int64(580_000_000), o.PriceMicro())
}

func TestPriceOracle_AllStablecoinsParsed(t *testing.T) {
	for addrStr := range BSCStablecoins {
		_, err := fastabi.ParseAddress(addrStr)
		assert.NoError(t, err, "invalid stablecoin address: %s", addrStr)
	}
}
