package roles

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUpdateInputFieldNames(t *testing.T) {
	name := "Admin"
	desc := "full access"
	color := "#ff0000"
	hier := int32(100)
	isDefault := true
	in := UpdateInput{
		Name:        &name,
		Description: &desc,
		Color:       &color,
		Permissions: []string{"*"},
		Hierarchy:   &hier,
		IsDefault:   &isDefault,
	}
	assert.Equal(t, []string{
		"name", "description", "color", "permissions", "hierarchy", "isDefault",
	}, in.FieldNames())
	assert.Equal(t, []string{}, UpdateInput{}.FieldNames())
}
