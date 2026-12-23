package common

import "encoding/json"

// StringsFromJSON decodes a jsonb string array, tolerating malformed data
// (mirrors the TS safeJsonArray helper: bad input yields an empty slice).
func StringsFromJSON(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

// StringsToJSON encodes a string array for jsonb storage. nil encodes as [].
func StringsToJSON(values []string) []byte {
	if values == nil {
		values = []string{}
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return []byte("[]")
	}
	return raw
}

// Int32sFromJSON decodes a jsonb number array (e.g. reservedPorts), tolerating
// malformed data (empty slice on error).
func Int32sFromJSON(raw []byte) []int32 {
	if len(raw) == 0 {
		return []int32{}
	}
	var out []int32
	if err := json.Unmarshal(raw, &out); err != nil {
		return []int32{}
	}
	if out == nil {
		return []int32{}
	}
	return out
}

// StringMapFromJSON decodes a jsonb string->string object (e.g. environment),
// tolerating malformed data (empty map on error).
func StringMapFromJSON(raw []byte) map[string]string {
	if len(raw) == 0 {
		return map[string]string{}
	}
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]string{}
	}
	if out == nil {
		return map[string]string{}
	}
	return out
}

// StringMapToJSON encodes a string->string map for jsonb storage. nil encodes as {}.
func StringMapToJSON(values map[string]string) []byte {
	if values == nil {
		values = map[string]string{}
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return []byte("{}")
	}
	return raw
}
