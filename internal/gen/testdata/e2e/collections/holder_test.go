package fixture

import (
	"math"
	"reflect"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

func filledHolder() *Holder {
	return &Holder{
		ItemByUint32:  map[uint32]*Item{1: {Id: "one"}, math.MaxUint32: {Id: "max"}},
		CountByUint32: map[uint32]int32{7: 70},
		NameByUint64:  map[uint64]string{1 << 40: "big"},
		Values:        []*structpb.Value{structpb.NewStringValue("first"), structpb.NewNumberValue(2)},
		Structs:       []*structpb.Struct{publicAndSecret("first"), publicAndSecret("second")},
		ValueByName:   map[string]*structpb.Value{"a": structpb.NewStringValue("first"), "b": structpb.NewNumberValue(2)},
		StructByName:  map[string]*structpb.Struct{"a": publicAndSecret("first"), "b": publicAndSecret("second")},
		NameByFlag:    map[bool]string{true: "yes", false: "no"},
		ItemByFlag:    map[bool]*Item{true: {Id: "on"}, false: {Id: "off"}},
		CountByInt32:  map[int32]int32{-7: -70, 7: 70},
	}
}

func publicAndSecret(public string) *structpb.Struct {
	return &structpb.Struct{Fields: map[string]*structpb.Value{
		"public": structpb.NewStringValue(public),
		"secret": structpb.NewStringValue("hidden"),
	}}
}

func fieldsWhere(h *Holder, isZero bool) []string {
	v := reflect.ValueOf(h).Elem()
	var names []string
	for i := range v.NumField() {
		if v.Field(i).IsZero() == isZero {
			names = append(names, v.Type().Field(i).Name)
		}
	}
	return names
}

func TestFilledHolderSetsEveryField(t *testing.T) {
	if unset := fieldsWhere(filledHolder(), true); len(unset) != 0 {
		t.Fatalf("filledHolder leaves %v zero, so no test sees what the generated code does to them", unset)
	}
}

func requireSameHolder(t *testing.T, got, want *Holder) {
	t.Helper()
	gv, wv := reflect.ValueOf(got).Elem(), reflect.ValueOf(want).Elem()
	for i := range gv.NumField() {
		if !isSameValue(gv.Field(i), wv.Field(i)) {
			t.Errorf("%s differs:\n got %v\nwant %v", gv.Type().Field(i).Name, gv.Field(i), wv.Field(i))
		}
	}
}

func isSameValue(got, want reflect.Value) bool {
	if m, ok := got.Interface().(proto.Message); ok {
		return proto.Equal(m, want.Interface().(proto.Message))
	}
	switch got.Kind() {
	case reflect.Slice:
		if got.Len() != want.Len() {
			return false
		}
		for i := range got.Len() {
			if !isSameValue(got.Index(i), want.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Map:
		if got.Len() != want.Len() {
			return false
		}
		for _, k := range got.MapKeys() {
			w := want.MapIndex(k)
			if !w.IsValid() || !isSameValue(got.MapIndex(k), w) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(got.Interface(), want.Interface())
}
