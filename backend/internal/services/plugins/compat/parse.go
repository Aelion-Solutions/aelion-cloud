package compat

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// ParseCompatMatrix ports parseCompatMatrix.
func ParseCompatMatrix(raw, expectedProduct string) (CompatMatrix, error) {
	var parsed any
	if err := yaml.Unmarshal([]byte(raw), &parsed); err != nil {
		return CompatMatrix{}, fmt.Errorf("COMPAT_MATRIX_INVALID: Invalid compat YAML: %w", err)
	}
	doc, ok := parsed.(map[string]any)
	if !ok {
		return CompatMatrix{}, fmt.Errorf("COMPAT_MATRIX_INVALID: Compat matrix must be a YAML object")
	}
	product, ok := doc["product"].(string)
	if !ok || strings.TrimSpace(product) == "" {
		return CompatMatrix{}, fmt.Errorf("COMPAT_MATRIX_INVALID: Compat matrix requires product")
	}
	if strings.TrimSpace(product) != expectedProduct {
		return CompatMatrix{}, fmt.Errorf("COMPAT_MATRIX_INVALID: Compat product mismatch (expected %s, got %s)", expectedProduct, product)
	}
	schema, ok := doc["schemaVersion"].(int)
	if !ok {
		if f, ok := doc["schemaVersion"].(float64); ok {
			schema = int(f)
		}
	}
	if schema != 1 {
		return CompatMatrix{}, fmt.Errorf("COMPAT_MATRIX_INVALID: Unsupported compat schemaVersion: %v", doc["schemaVersion"])
	}
	backendsRaw, ok := doc["backends"].([]any)
	if !ok {
		return CompatMatrix{}, fmt.Errorf("COMPAT_MATRIX_INVALID: Compat matrix requires backends array")
	}
	proxiesRaw, ok := doc["proxies"].([]any)
	if !ok {
		return CompatMatrix{}, fmt.Errorf("COMPAT_MATRIX_INVALID: Compat matrix requires proxies array (may be empty)")
	}
	backends := make([]CompatBackendRow, 0, len(backendsRaw))
	for i, item := range backendsRaw {
		row, err := parseBackendRow(item, i)
		if err != nil {
			return CompatMatrix{}, err
		}
		backends = append(backends, row)
	}
	proxies := make([]CompatProxyRow, 0, len(proxiesRaw))
	for i, item := range proxiesRaw {
		row, err := parseProxyRow(item, i)
		if err != nil {
			return CompatMatrix{}, err
		}
		proxies = append(proxies, row)
	}
	return CompatMatrix{
		Product:       expectedProduct,
		SchemaVersion: 1,
		Backends:      backends,
		Proxies:       proxies,
	}, nil
}

func parseBackendRow(raw any, index int) (CompatBackendRow, error) {
	row, ok := raw.(map[string]any)
	if !ok {
		return CompatBackendRow{}, fmt.Errorf("COMPAT_MATRIX_INVALID: backends[%d] must be an object", index)
	}
	artifact, ok := row["artifact"].(string)
	if !ok || strings.TrimSpace(artifact) == "" {
		return CompatBackendRow{}, fmt.Errorf("COMPAT_MATRIX_INVALID: backends[%d].artifact must be a non-empty string", index)
	}
	software, err := stringArray(row["software"], fmt.Sprintf("backends[%d].software", index))
	if err != nil {
		return CompatBackendRow{}, fmt.Errorf("COMPAT_MATRIX_INVALID: %s", err.Error())
	}
	mcMin, ok := row["mcMin"].(string)
	mcMax, ok2 := row["mcMax"].(string)
	if !ok || !ok2 || strings.TrimSpace(mcMin) == "" || strings.TrimSpace(mcMax) == "" {
		return CompatBackendRow{}, fmt.Errorf("COMPAT_MATRIX_INVALID: backends[%d] requires mcMin and mcMax", index)
	}
	return CompatBackendRow{
		Artifact: strings.TrimSpace(artifact),
		Software: software,
		McMin:    strings.TrimSpace(mcMin),
		McMax:    strings.TrimSpace(mcMax),
	}, nil
}

func parseProxyRow(raw any, index int) (CompatProxyRow, error) {
	row, ok := raw.(map[string]any)
	if !ok {
		return CompatProxyRow{}, fmt.Errorf("COMPAT_MATRIX_INVALID: proxies[%d] must be an object", index)
	}
	artifact, ok := row["artifact"].(string)
	if !ok || strings.TrimSpace(artifact) == "" {
		return CompatProxyRow{}, fmt.Errorf("COMPAT_MATRIX_INVALID: proxies[%d].artifact must be a non-empty string", index)
	}
	software, err := stringArray(row["software"], fmt.Sprintf("proxies[%d].software", index))
	if err != nil {
		return CompatProxyRow{}, fmt.Errorf("COMPAT_MATRIX_INVALID: %s", err.Error())
	}
	out := CompatProxyRow{Artifact: strings.TrimSpace(artifact), Software: software}
	if apiMin, ok := row["apiMin"]; ok && apiMin != nil {
		s, ok := apiMin.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return CompatProxyRow{}, fmt.Errorf("COMPAT_MATRIX_INVALID: proxies[%d].apiMin must be a non-empty string when set", index)
		}
		out.APIMin = strings.TrimSpace(s)
	}
	return out, nil
}

func stringArray(raw any, label string) ([]string, error) {
	arr, ok := raw.([]any)
	if !ok || len(arr) == 0 {
		return nil, fmt.Errorf("%s must be a non-empty string array", label)
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		s, ok := item.(string)
		if !ok || s == "" {
			return nil, fmt.Errorf("%s must be a non-empty string array", label)
		}
		out = append(out, strings.TrimSpace(s))
	}
	return out, nil
}
