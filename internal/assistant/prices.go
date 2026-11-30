package assistant

import (
	"math"
	"regexp"
)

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

// datedModel matches the trailing date of a pinned model id.
var datedModel = regexp.MustCompile(`-\d{8}$`)

// anthropicPrice finds a model's price: the id as given, then without a
// trailing -YYYYMMDD date.
func anthropicPrice(model string) ([2]float64, bool) {
	if p, ok := anthropicPrices[model]; ok {
		return p, true
	}
	p, ok := anthropicPrices[datedModel.ReplaceAllString(model, "")]
	return p, ok
}

// anthropicCost is a call's cost in millionths of a dollar, and whether the
// model's price is known. Dollars per million tokens is millionths of a
// dollar per token. A model with no listed price (Anthropic's fallback
// models are not listed) is priced as the model that was asked for, so a
// call never counts as nothing; only when neither is listed is it unknown.
func anthropicCost(model, requested string, in, out int) (int64, bool) {
	p, ok := anthropicPrice(model)
	if !ok {
		p, ok = anthropicPrice(requested)
	}
	if !ok {
		return 0, false
	}
	return int64(math.Round(float64(in)*p[0] + float64(out)*p[1])), true
}
