// validators.go ports backend/services/templates/validators.ts.
package templates

import (
	"regexp"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

var (
	serverSoftwareWire = []string{"paper", "spigot", "velocity", "bungeecord", "forge", "fabric", "vanilla", "custom"}
	categoryWire       = []string{"lobby", "game", "survival", "creative", "proxy", "custom"}
	proxySoftware      = map[string]struct{}{"velocity": {}, "bungeecord": {}}
	serverSoftwareDB   = map[string]struct{}{
		"PAPER": {}, "SPIGOT": {}, "VELOCITY": {}, "BUNGEECORD": {}, "FORGE": {},
		"FABRIC": {}, "VANILLA": {}, "CUSTOM": {},
	}
	categoryDB = map[string]struct{}{
		"LOBBY": {}, "GAME": {}, "SURVIVAL": {}, "CREATIVE": {}, "PROXY": {}, "CUSTOM": {},
	}
	minecraftVersionRegex = regexp.MustCompile(`^\d+(?:\.\d+)+(?:-[a-zA-Z0-9.]+)?$`)
	maxTemplateNameLength = 100
)

// ValidationResult mirrors the TS ValidationResult type.
type ValidationResult struct {
	Valid bool
	Error string
}

func validationOK() ValidationResult            { return ValidationResult{Valid: true} }
func validationErr(msg string) ValidationResult { return ValidationResult{Valid: false, Error: msg} }

// NormalizeServerSoftwareWire ports normalizeServerSoftwareWire.
func NormalizeServerSoftwareWire(software string) string {
	software = strings.TrimSpace(software)
	if software == "" {
		return ""
	}
	if sw := mappers.ServerSoftwareFromJSON(software); sw != types.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED {
		return mappers.ServerSoftwareToJSON(sw)
	}
	if _, ok := serverSoftwareDB[strings.ToUpper(software)]; ok {
		return mappers.ServerSoftwareToJSON(mappers.ServerSoftwareFromDb(strings.ToUpper(software)))
	}
	return ""
}

// NormalizeTemplateCategoryWire ports normalizeTemplateCategoryWire.
func NormalizeTemplateCategoryWire(category string) string {
	category = strings.TrimSpace(category)
	if category == "" {
		return ""
	}
	if cat := templateCategoryFromJSON(category); cat != types.TemplateCategory_TEMPLATE_CATEGORY_UNSPECIFIED {
		return templateCategoryToJSON(cat)
	}
	upper := strings.ToUpper(category)
	if _, ok := categoryDB[upper]; ok {
		return templateCategoryToJSON(templateCategoryFromDB(upper))
	}
	return ""
}

func templateCategoryFromJSON(s string) types.TemplateCategory {
	switch strings.ToLower(s) {
	case "lobby":
		return types.TemplateCategory_TEMPLATE_CATEGORY_LOBBY
	case "game":
		return types.TemplateCategory_TEMPLATE_CATEGORY_GAME
	case "survival":
		return types.TemplateCategory_TEMPLATE_CATEGORY_SURVIVAL
	case "creative":
		return types.TemplateCategory_TEMPLATE_CATEGORY_CREATIVE
	case "proxy":
		return types.TemplateCategory_TEMPLATE_CATEGORY_PROXY
	case "custom":
		return types.TemplateCategory_TEMPLATE_CATEGORY_CUSTOM
	default:
		return types.TemplateCategory_TEMPLATE_CATEGORY_UNSPECIFIED
	}
}

func templateCategoryToJSON(c types.TemplateCategory) string {
	switch c {
	case types.TemplateCategory_TEMPLATE_CATEGORY_LOBBY:
		return "lobby"
	case types.TemplateCategory_TEMPLATE_CATEGORY_GAME:
		return "game"
	case types.TemplateCategory_TEMPLATE_CATEGORY_SURVIVAL:
		return "survival"
	case types.TemplateCategory_TEMPLATE_CATEGORY_CREATIVE:
		return "creative"
	case types.TemplateCategory_TEMPLATE_CATEGORY_PROXY:
		return "proxy"
	case types.TemplateCategory_TEMPLATE_CATEGORY_CUSTOM:
		return "custom"
	default:
		return "custom"
	}
}

func templateCategoryFromDB(value string) types.TemplateCategory {
	switch value {
	case "LOBBY":
		return types.TemplateCategory_TEMPLATE_CATEGORY_LOBBY
	case "GAME":
		return types.TemplateCategory_TEMPLATE_CATEGORY_GAME
	case "SURVIVAL":
		return types.TemplateCategory_TEMPLATE_CATEGORY_SURVIVAL
	case "CREATIVE":
		return types.TemplateCategory_TEMPLATE_CATEGORY_CREATIVE
	case "PROXY":
		return types.TemplateCategory_TEMPLATE_CATEGORY_PROXY
	case "CUSTOM":
		return types.TemplateCategory_TEMPLATE_CATEGORY_CUSTOM
	default:
		return types.TemplateCategory_TEMPLATE_CATEGORY_UNSPECIFIED
	}
}

func templateCategoryToDB(c types.TemplateCategory) db.TemplateCategory {
	switch c {
	case types.TemplateCategory_TEMPLATE_CATEGORY_LOBBY:
		return db.TemplateCategoryLOBBY
	case types.TemplateCategory_TEMPLATE_CATEGORY_GAME:
		return db.TemplateCategoryGAME
	case types.TemplateCategory_TEMPLATE_CATEGORY_SURVIVAL:
		return db.TemplateCategorySURVIVAL
	case types.TemplateCategory_TEMPLATE_CATEGORY_CREATIVE:
		return db.TemplateCategoryCREATIVE
	case types.TemplateCategory_TEMPLATE_CATEGORY_PROXY:
		return db.TemplateCategoryPROXY
	case types.TemplateCategory_TEMPLATE_CATEGORY_CUSTOM:
		return db.TemplateCategoryCUSTOM
	default:
		return db.TemplateCategoryGAME
	}
}

// ValidateTemplateName ports validateTemplateName.
func ValidateTemplateName(name string) ValidationResult {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return validationErr("Template name is required")
	}
	if len(trimmed) > maxTemplateNameLength {
		return validationErr("Template name must not exceed 100 characters")
	}
	if common.HasControlChars(name) {
		return validationErr("Template name contains invalid control characters")
	}
	return validationOK()
}

// ValidateServerSoftware ports validateServerSoftware.
func ValidateServerSoftware(software string) ValidationResult {
	if strings.TrimSpace(software) == "" {
		return validationOK()
	}
	normalized := NormalizeServerSoftwareWire(software)
	if normalized == "" || !contains(serverSoftwareWire, normalized) {
		return validationErr("Invalid server software. Must be one of: " + strings.Join(serverSoftwareWire, ", "))
	}
	return validationOK()
}

// ValidateCategory ports validateCategory.
func ValidateCategory(category string) ValidationResult {
	if strings.TrimSpace(category) == "" {
		return validationOK()
	}
	normalized := NormalizeTemplateCategoryWire(category)
	if normalized == "" || !contains(categoryWire, normalized) {
		return validationErr("Invalid category. Must be one of: " + strings.Join(categoryWire, ", "))
	}
	return validationOK()
}

// ValidateMinecraftVersion ports validateMinecraftVersion.
func ValidateMinecraftVersion(version string) ValidationResult {
	if version != "" && !minecraftVersionRegex.MatchString(version) {
		return validationErr("Invalid Minecraft version format")
	}
	return validationOK()
}

// ValidateTemplateCompatibility ports validateTemplateCompatibility.
func ValidateTemplateCompatibility(software, category string) ValidationResult {
	sw := NormalizeServerSoftwareWire(software)
	cat := NormalizeTemplateCategoryWire(category)
	if sw == "" || cat == "" {
		return validationErr("Invalid software or category for compatibility check")
	}
	if cat == "proxy" {
		if _, ok := proxySoftware[sw]; !ok {
			return validationErr("Proxy category requires velocity or bungeecord software")
		}
	}
	if cat != "proxy" {
		if _, ok := proxySoftware[sw]; ok {
			return validationErr("Velocity/BungeeCord templates must use proxy category")
		}
	}
	return validationOK()
}

// ValidateTemplateDefaultConfig ports validateTemplateDefaultConfig.
func ValidateTemplateDefaultConfig(defaultConfig map[string]any) ValidationResult {
	memory, ok := defaultConfig["memory"].(float64)
	if !ok {
		if mi, okInt := defaultConfig["memory"].(int); okInt {
			memory = float64(mi)
		} else {
			return validationErr("defaultConfig.memory must be a positive number")
		}
	}
	if memory <= 0 {
		return validationErr("defaultConfig.memory must be a positive number")
	}
	if plugins, ok := defaultConfig["plugins"]; ok {
		arr, okArr := plugins.([]any)
		if !okArr {
			return validationErr("defaultConfig.plugins must be a string[]")
		}
		seen := make(map[string]struct{})
		for _, item := range arr {
			s, okStr := item.(string)
			if !okStr {
				return validationErr("defaultConfig.plugins must be a string[]")
			}
			norm := strings.ToLower(strings.TrimSpace(s))
			if norm == "" {
				continue
			}
			if _, dup := seen[norm]; dup {
				return validationErr("defaultConfig.plugins contains duplicate entries")
			}
			seen[norm] = struct{}{}
		}
	}
	return validationOK()
}

func contains(slice []string, v string) bool {
	for _, s := range slice {
		if s == v {
			return true
		}
	}
	return false
}

// ToServiceError converts a validation result to a ServiceError when invalid.
func (v ValidationResult) ToServiceError(code string) *common.ServiceError {
	if v.Valid {
		return nil
	}
	return common.Err(v.Error, code)
}
