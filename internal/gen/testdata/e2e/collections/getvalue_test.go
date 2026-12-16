package fixture

import (
	"strings"
	"testing"
	"unsafe"

	"google.golang.org/protobuf/types/known/structpb"
)

type valueAtPath struct {
	path string
	read func(unsafe.Pointer) any
	want any
}

func requireValuesAtPaths(t *testing.T, h *Holder, cases []valueAtPath) {
	t.Helper()
	for _, c := range cases {
		ptr, _, err := h.GetValueUnsafePointer([]byte(c.path))
		if err != nil {
			t.Errorf("GetValueUnsafePointer(%s): %v", c.path, err)
			continue
		}
		if got := c.read(ptr); got != c.want {
			t.Errorf("GetValueUnsafePointer(%s) points at %v; want %v", c.path, got, c.want)
		}
	}
}

func requireErrorsAtPaths(t *testing.T, h *Holder, paths map[string]string) {
	t.Helper()
	for path, wantError := range paths {
		_, _, err := h.GetValueUnsafePointer([]byte(path))
		if err == nil {
			t.Errorf("GetValueUnsafePointer(%s) found a value; want an error", path)
			continue
		}
		if !strings.Contains(err.Error(), wantError) {
			t.Errorf("GetValueUnsafePointer(%s) error %q does not mention %q", path, err, wantError)
		}
	}
}

func TestGetValueFindsAnUnsignedKey(t *testing.T) {
	h := filledHolder()
	requireValuesAtPaths(t, h, []valueAtPath{
		{"Holder.ItemByUint32.1", func(p unsafe.Pointer) any { return *(**Item)(p) }, h.ItemByUint32[1]},
		{"Holder.ItemByUint32.4294967295", func(p unsafe.Pointer) any { return *(**Item)(p) }, h.ItemByUint32[4294967295]},
		{"Holder.ItemByUint32.1.Id", func(p unsafe.Pointer) any { return *(*string)(p) }, "one"},
		{"Holder.CountByUint32.7", func(p unsafe.Pointer) any { return *(*int32)(p) }, int32(70)},
		{"Holder.NameByUint64.1099511627776", func(p unsafe.Pointer) any { return *(*string)(p) }, "big"},
	})
}

func TestGetValueFindsAStructpbSliceElementByIndex(t *testing.T) {
	h := filledHolder()
	requireValuesAtPaths(t, h, []valueAtPath{
		{"Holder.Values.1", func(p unsafe.Pointer) any { return *(**structpb.Value)(p) }, h.Values[1]},
		{"Holder.Structs.0", func(p unsafe.Pointer) any { return *(**structpb.Struct)(p) }, h.Structs[0]},
	})
}

func TestGetValueDoesNotDescendIntoAStructpbSliceElement(t *testing.T) {
	requireErrorsAtPaths(t, filledHolder(), map[string]string{
		"Holder.Values.1.kind":    "not a nested structure",
		"Holder.Structs.0.public": "not a nested structure",
		"Holder.Structs.2":        "invalid index for slice Structs: 2",
	})
}

func TestGetValueFindsAStructpbMapValueByKey(t *testing.T) {
	h := filledHolder()
	requireValuesAtPaths(t, h, []valueAtPath{
		{"Holder.ValueByName.b", func(p unsafe.Pointer) any { return *(**structpb.Value)(p) }, h.ValueByName["b"]},
		{"Holder.StructByName.a", func(p unsafe.Pointer) any { return *(**structpb.Struct)(p) }, h.StructByName["a"]},
	})
}

func TestGetValueDoesNotDescendIntoAStructpbMapValue(t *testing.T) {
	requireErrorsAtPaths(t, filledHolder(), map[string]string{
		"Holder.ValueByName.b.kind":    "not a nested structure",
		"Holder.StructByName.a.public": "not a nested structure",
		"Holder.StructByName.c":        "key not found in map StructByName: c",
	})
}

func TestGetValueFindsABoolKey(t *testing.T) {
	h := filledHolder()
	requireValuesAtPaths(t, h, []valueAtPath{
		{"Holder.NameByFlag.true", func(p unsafe.Pointer) any { return *(*string)(p) }, "yes"},
		{"Holder.NameByFlag.false", func(p unsafe.Pointer) any { return *(*string)(p) }, "no"},
		{"Holder.ItemByFlag.false", func(p unsafe.Pointer) any { return *(**Item)(p) }, h.ItemByFlag[false]},
		{"Holder.ItemByFlag.true.Id", func(p unsafe.Pointer) any { return *(*string)(p) }, "on"},
	})
}

func TestGetValueRejectsABoolKeyItCannotRead(t *testing.T) {
	requireErrorsAtPaths(t, filledHolder(), map[string]string{
		"Holder.NameByFlag.yes":     "invalid key for map NameByFlag: yes",
		"Holder.ItemByFlag.on":      "invalid key for map ItemByFlag: on",
		"Holder.NameByFlag.true.Id": "not a nested structure",
	})
}

func TestGetValueRejectsAnUnsignedKeyItCannotFind(t *testing.T) {
	requireErrorsAtPaths(t, filledHolder(), map[string]string{
		"Holder.CountByUint32.8":     "key not found",
		"Holder.CountByUint32.seven": "invalid key for map CountByUint32: seven",
		"Holder.CountByUint32.-1":    "invalid key for map CountByUint32: -1",
		"Holder.ItemByUint32.2":      "key not found",
	})
}

func TestGetValueFindsASignedKey(t *testing.T) {
	requireValuesAtPaths(t, filledHolder(), []valueAtPath{
		{"Holder.CountByInt32.7", func(p unsafe.Pointer) any { return *(*int32)(p) }, int32(70)},
		{"Holder.CountByInt32.-7", func(p unsafe.Pointer) any { return *(*int32)(p) }, int32(-70)},
	})
}

func TestGetValueRejectsAnIntegerKeyThatOverflowsTheKeyType(t *testing.T) {
	requireErrorsAtPaths(t, filledHolder(), map[string]string{
		"Holder.CountByInt32.4294967303":  "invalid key for map CountByInt32: 4294967303",
		"Holder.CountByInt32.-4294967289": "invalid key for map CountByInt32: -4294967289",
		"Holder.CountByUint32.4294967303": "invalid key for map CountByUint32: 4294967303",
		"Holder.ItemByUint32.4294967297":  "invalid key for map ItemByUint32: 4294967297",
	})
}
