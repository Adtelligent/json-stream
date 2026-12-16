package fixture

import (
	"reflect"
	"testing"
	"unsafe"

	"google.golang.org/protobuf/types/known/structpb"
)

func TestCopyEqualsTheOriginal(t *testing.T) {
	requireSameHolder(t, filledHolder().Copy(), filledHolder())

	var dst Holder
	dst.CopyFrom(filledHolder())
	requireSameHolder(t, &dst, filledHolder())
}

func TestCopyIsIndependentOfTheOriginal(t *testing.T) {
	orig := filledHolder()
	c := orig.Copy()

	c.ItemByUint32[1].Id = "changed"
	c.ItemByUint32[2] = &Item{Id: "added"}
	c.CountByUint32[7] = 0
	c.NameByUint64[1<<40] = "changed"
	c.Values[0].Kind = &structpb.Value_StringValue{StringValue: "changed"}
	c.Values[1] = structpb.NewBoolValue(true)
	c.Structs[0].Fields["public"] = structpb.NewStringValue("changed")
	delete(c.Structs[1].Fields, "secret")
	c.ValueByName["a"].Kind = &structpb.Value_StringValue{StringValue: "changed"}
	c.ValueByName["c"] = structpb.NewBoolValue(true)
	c.StructByName["a"].Fields["public"] = structpb.NewStringValue("changed")
	delete(c.StructByName["b"].Fields, "secret")
	c.NameByFlag[true] = "changed"
	c.ItemByFlag[false].Id = "changed"
	delete(c.ItemByFlag, true)
	c.CountByInt32[7] = 0

	requireSameHolder(t, orig, filledHolder())
}

type subtreeSharer struct {
	touchedField string
}

func (s subtreeSharer) Redefine(typ string, path, field []byte, src unsafe.Pointer, dst unsafe.Pointer) RedefineResult {
	return RedefineKeep
}

func (s subtreeSharer) SubtreeTouched(path, field []byte) bool {
	return string(path) == "Holder" && string(field) == s.touchedField
}

func TestCopyWithASubtreeSharerSharesTheStructpbSlicesNoRuleTouches(t *testing.T) {
	orig := filledHolder()
	c := orig.CopyWithRedefiner(subtreeSharer{touchedField: "Values"})

	requireSameHolder(t, c, filledHolder())
	if c.Values[0] == orig.Values[0] {
		t.Error("Values is shared with the original although the sharer says a rule touches it")
	}
	if &c.Structs[0] != &orig.Structs[0] {
		t.Error("Structs is cloned although no rule touches it")
	}
}

func TestCopyWithASubtreeSharerSharesTheStructpbMapsNoRuleTouches(t *testing.T) {
	orig := filledHolder()
	c := orig.CopyWithRedefiner(subtreeSharer{touchedField: "ValueByName"})

	requireSameHolder(t, c, filledHolder())
	if c.ValueByName["a"] == orig.ValueByName["a"] {
		t.Error("ValueByName is shared with the original although the sharer says a rule touches it")
	}
	if !isSameMap(c.StructByName, orig.StructByName) {
		t.Error("StructByName is cloned although no rule touches it")
	}
}

func TestCopyWithARedefinerThatSharesNothingClonesTheStructpbCollections(t *testing.T) {
	orig := filledHolder()
	c := orig.CopyWithRedefiner(DefaultFieldsRedefiner)

	if &c.Values[0] == &orig.Values[0] || c.Values[0] == orig.Values[0] {
		t.Error("Values shares its elements with the original")
	}
	if &c.Structs[0] == &orig.Structs[0] || c.Structs[0] == orig.Structs[0] {
		t.Error("Structs shares its elements with the original")
	}
	if isSameMap(c.ValueByName, orig.ValueByName) || c.ValueByName["a"] == orig.ValueByName["a"] {
		t.Error("ValueByName shares its values with the original")
	}
	if isSameMap(c.StructByName, orig.StructByName) || c.StructByName["a"] == orig.StructByName["a"] {
		t.Error("StructByName shares its values with the original")
	}
}

func isSameMap[K comparable, V any](a, b map[K]V) bool {
	return reflect.ValueOf(a).UnsafePointer() == reflect.ValueOf(b).UnsafePointer()
}
