// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored response normalizer. PriceBuddy is a Laravel API: every list
// and detail response is wrapped in a JSON:API-ish envelope
// {"data": <array|object>, "links": {...}, "meta": {...}}. The generic client
// returns the body verbatim, so without this the absorbed read commands would
// surface the raw envelope under their provenance wrapper, breaking --select,
// --compact, CSV, and table rendering (which all expect the bare array/object).
//
// unwrapDataEnvelope strips the Laravel envelope so live reads match the shape
// the local store already returns. It only unwraps when the object carries a
// "data" key alongside a "links" or "meta" sibling, so non-enveloped responses
// (auth tokens, error bodies, plain arrays) pass through untouched.

package cli

import "encoding/json"

func unwrapDataEnvelope(raw json.RawMessage) json.RawMessage {
	trimmed := trimLeadingSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return raw
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return raw
	}
	data, hasData := obj["data"]
	if !hasData {
		return raw
	}
	_, hasLinks := obj["links"]
	_, hasMeta := obj["meta"]
	if !hasLinks && !hasMeta {
		return raw
	}
	return data
}

func trimLeadingSpace(b json.RawMessage) json.RawMessage {
	i := 0
	for i < len(b) {
		switch b[i] {
		case ' ', '\t', '\n', '\r':
			i++
		default:
			return b[i:]
		}
	}
	return b[i:]
}
