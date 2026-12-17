package core

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

func checkAllTruePermissions[P, M any](t *testing.T, convert func(P) M) {
	t.Helper()
	var src P
	sv := reflect.ValueOf(&src).Elem()
	for i := range sv.NumField() {
		sv.Field(i).SetBool(true)
	}
	dst := convert(src)
	dv := reflect.ValueOf(dst)
	require.Equal(t, sv.NumField(), dv.NumField(), "field count mismatch between %T and %T", src, dst)
	for i := range dv.NumField() {
		require.True(t, dv.Field(i).Bool(), "%T.%s was not mapped", dst, dv.Type().Field(i).Name)
	}
}

func TestPermissionsDTOMapsAllFields(t *testing.T) {
	checkAllTruePermissions(t, organizationPermissionsDTO)
	checkAllTruePermissions(t, teamPermissionsDTO)
	checkAllTruePermissions(t, problemPermissionsDTO)
	checkAllTruePermissions(t, contestPermissionsDTO)
	checkAllTruePermissions(t, contestProblemPermissionsDTO)
	checkAllTruePermissions(t, memberPermissionsDTO)
}
