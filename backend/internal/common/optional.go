package common

import "encoding/json"

// OptionalString distinguishes an absent JSON key (Set=false) from an
// explicit null (Set=true, Value=nil) from an explicit string value
// (Set=true, Value=&s) - ports the TS `value === undefined` vs
// `value === null` vs `value` tri-state used by relation PATCH payloads.
type OptionalString struct {
	Set   bool
	Value *string
}

func (o *OptionalString) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	o.Value = &s
	return nil
}
