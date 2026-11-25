package main

type rate struct {
	input, cached, write, output float64
	longThreshold                int64
}

// Standard API text prices in USD per million tokens, verified 2026-11-25.
// https://developers.openai.com/api/docs/pricing
var rates = map[string]rate{
	"gpt-6.2-sol":   {2, 0.10, 2.50, 10, 272_000},
	"gpt-6.2-astra": {8, 0.40, 10, 40, 272_000},
	"gpt-6.1-sol":   {2, 0.10, 2.50, 10, 272_000},
	"gpt-6.1-terra": {1, 0.05, 1.25, 5, 272_000},
	"gpt-6-astra":   {10, 1, 12.50, 50, 272_000},
	"gpt-6-luna":    {0.10, 0.01, 0.125, 0.50, 272_000},
	"gpt-5.3-codex": {1.75, 0.175, 0, 14, 0},
}

func estimate(model string, tokens usage, singleRequest bool) (float64, bool) {
	price, ok := rates[model]
	if !ok || (tokens.Write > 0 && price.write == 0) {
		return 0, false
	}
	if price.longThreshold > 0 && tokens.Input > price.longThreshold {
		if !singleRequest {
			return 0, false
		}
		price.input *= 2
		price.cached *= 2
		price.write *= 2
		price.output *= 1.5
	}
	uncached := tokens.Input - tokens.Cached - tokens.Write
	usd := float64(uncached)*price.input + float64(tokens.Cached)*price.cached +
		float64(tokens.Write)*price.write + float64(tokens.Output)*price.output
	return usd / 1_000_000, true
}
