package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServiceErrorNilErrorDoesNotPanic(t *testing.T) {
	t.Parallel()
	var err *ServiceError
	assert.Equal(t, "", err.Error())
}

func TestAsError(t *testing.T) {
	t.Parallel()

	require.NoError(t, AsError(nil))

	boxed := AsError(Err("not found", "NOT_FOUND"))
	require.EqualError(t, boxed, "not found")
	var se *ServiceError
	require.ErrorAs(t, boxed, &se)
	assert.Equal(t, "NOT_FOUND", se.Code)
}
