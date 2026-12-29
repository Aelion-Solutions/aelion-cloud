package plugins

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const maxModuleEntries = 64

// ModuleEntry is one ticked module or plugin. ID is a catalog package or a custom source.
type ModuleEntry struct {
	ID       string `json:"id"`
	Required bool   `json:"required"`
	// Version overrides the approved version, for example to test an update on one group.
	Version string `json:"version,omitempty"`
}

// ModuleOverrides is how a group differs from its template.
type ModuleOverrides struct {
	Add    []ModuleEntry `json:"add"`
	Remove []string      `json:"remove"`
}

// Origins of an entry in a server's resolved list.
const (
	ModuleOriginTemplate = "template"
	ModuleOriginGroup    = "group"
	ModuleOriginServer   = "server"
	ModuleOriginScope    = "scope"
)

type resolvedModule struct {
	ModuleEntry
	Origin string
}

// NormalizeModuleEntries trims and checks a module list. It never returns nil:
// an empty list means "no modules", which differs from having no list.
func NormalizeModuleEntries(in []ModuleEntry) ([]ModuleEntry, error) {
	if len(in) > maxModuleEntries {
		return nil, fmt.Errorf("a list can have at most %d modules", maxModuleEntries)
	}
	out := make([]ModuleEntry, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, e := range in {
		e.ID = strings.TrimSpace(e.ID)
		e.Version = strings.TrimPrefix(strings.TrimSpace(e.Version), "v")
		if !customIDRE.MatchString(e.ID) {
			return nil, fmt.Errorf("invalid module id %q", e.ID)
		}
		if e.ID == string(PackageAero) {
			return nil, fmt.Errorf("aero is always installed and can't be listed as a module")
		}
		if seen[e.ID] {
			return nil, fmt.Errorf("module %q is listed twice", e.ID)
		}
		if e.Version != "" {
			if err := validateVersionSegment(e.Version); err != nil {
				return nil, err
			}
		}
		seen[e.ID] = true
		out = append(out, e)
	}
	return out, nil
}

// NormalizeModuleOverrides trims and checks the differences of a group.
func NormalizeModuleOverrides(in ModuleOverrides) (ModuleOverrides, error) {
	add, err := NormalizeModuleEntries(in.Add)
	if err != nil {
		return ModuleOverrides{}, err
	}
	removed := make([]ModuleEntry, 0, len(in.Remove))
	for _, id := range in.Remove {
		removed = append(removed, ModuleEntry{ID: id})
	}
	if removed, err = NormalizeModuleEntries(removed); err != nil {
		return ModuleOverrides{}, err
	}
	out := ModuleOverrides{Add: add, Remove: make([]string, 0, len(removed))}
	for _, r := range removed {
		for _, a := range add {
			if a.ID == r.ID {
				return ModuleOverrides{}, fmt.Errorf("module %q is both added and removed", r.ID)
			}
		}
		out.Remove = append(out.Remove, r.ID)
	}
	return out, nil
}

// DecodeModuleEntries reads a stored list. nil means no list is set.
func DecodeModuleEntries(raw []byte) ([]ModuleEntry, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	list := []ModuleEntry{}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("read module list: %w", err)
	}
	return list, nil
}

// DecodeModuleOverrides reads the stored differences of a group. nil means none are set.
func DecodeModuleOverrides(raw []byte) (*ModuleOverrides, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	out := ModuleOverrides{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("read module overrides: %w", err)
	}
	return &out, nil
}

// resolveModuleList works out the list of one server. managed is false when no
// list is set anywhere, so the server keeps the plugin rules from before.
// scoped is only called for a group with differences on a template without a list.
func resolveModuleList(row db.GetServerModuleSourcesRow, scoped func() ([]ModuleEntry, error)) (list []resolvedModule, managed bool, err error) {
	if row.GroupID == nil {
		own, err := DecodeModuleEntries(row.Modules)
		if err != nil || own == nil {
			return nil, false, err
		}
		return withOrigin(own, ModuleOriginServer), true, nil
	}

	base, err := DecodeModuleEntries(row.TemplateModules)
	if err != nil {
		return nil, false, err
	}
	overrides, err := DecodeModuleOverrides(row.ModuleOverrides)
	if err != nil {
		return nil, false, err
	}
	if base == nil && overrides == nil {
		return nil, false, nil
	}
	origin := ModuleOriginTemplate
	if base == nil {
		origin = ModuleOriginScope
		if base, err = scoped(); err != nil {
			return nil, true, err
		}
	}
	list = withOrigin(base, origin)
	if overrides == nil {
		return list, true, nil
	}

	changed := make(map[string]bool, len(overrides.Add)+len(overrides.Remove))
	for _, id := range overrides.Remove {
		changed[id] = true
	}
	for _, e := range overrides.Add {
		changed[e.ID] = true
	}
	kept := make([]resolvedModule, 0, len(list)+len(overrides.Add))
	for _, m := range list {
		if !changed[m.ID] {
			kept = append(kept, m)
		}
	}
	return append(kept, withOrigin(overrides.Add, ModuleOriginGroup)...), true, nil
}

func withOrigin(entries []ModuleEntry, origin string) []resolvedModule {
	out := make([]resolvedModule, 0, len(entries))
	for _, e := range entries {
		out = append(out, resolvedModule{ModuleEntry: e, Origin: origin})
	}
	return out
}
