package assistant

import "math"

// Anthropic prices, in US dollars per million tokens (input, output), for
// counting spend against the monthly cap. Updated with releases; a model not
// listed counts as "at least" what is known (nothing). OpenRouter reports
// each call's cost itself. Haiku 5.5's price is for prompts up to 100K
// tokens, which the assistant's prompts stay under.
var anthropicPrices = map[string][2]float64{
	"claude-sonnet-5-5": {2, 10},
	"claude-haiku-5-5":  {0.10, 0.50},
	"claude-opus-5-5":   {4, 20},
}

// anthropicCost is a call's cost in millionths of a dollar, and whether the
// model's price is known. Dollars per million tokens is millionths of a
// dollar per token.
func anthropicCost(model string, in, out int) (int64, bool) {
	p, ok := anthropicPrices[model]
	if !ok {
		return 0, false
	}
	return int64(math.Round(float64(in)*p[0] + float64(out)*p[1])), true
}
