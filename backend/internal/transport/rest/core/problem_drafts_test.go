package core

import (
	"reflect"
	"testing"

	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/stretchr/testify/require"
)

// Fill every reachable field so model additions are covered automatically; recursive types nest once.
func fill(v reflect.Value, n *int) {
	*n++
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), n)
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); f.Kind() == reflect.Slice && f.Type().Elem() == v.Type() {
				f.Set(reflect.MakeSlice(f.Type(), 0, 0))
				continue
			}
			fill(v.Field(i), n)
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0), n)
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		key, elem := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fill(key, n)
		fill(elem, n)
		v.SetMapIndex(key, elem)
	case reflect.Array:
		for i := range v.Len() {
			v.Index(i).SetUint(uint64(*n + i)) //nolint:gosec // small test values
		}
	case reflect.String:
		v.SetString("text")
	case reflect.Int, reflect.Int32, reflect.Int64:
		v.SetInt(int64(*n * 100))
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Float64:
		v.SetFloat(float64(*n) + 0.5)
	default:
		panic("fill: unsupported kind " + v.Kind().String())
	}
}

// Every draft field must round-trip through the contract to survive a workshop save.
func TestDraftSurvivesContractRoundTrip(t *testing.T) {
	var d model.Draft
	n := 0
	fill(reflect.ValueOf(&d).Elem(), &n)
	d.Type, d.Grading = "standard", "points"
	// Input.Key is a server-managed internal not exposed in the draft API contract.
	d.Testset.Aggregate = "min"
	d.Tests[0].Input.Mode = "generator"
	d.Tests[0].Input.Key = ""
	d.Tests[0].Answer.Mode = "generated"

	contract := draftToContract(d)
	back, err := draftFromContract(contract)
	require.NoError(t, err)
	require.Equal(t, d, *back)
}
