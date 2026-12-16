package gen

import (
	"reflect"
	"testing"
)

func TestFieldWriteIsDecidedByShapePolicyAndVariant(t *testing.T) {
	const (
		named   = `protobuf:"bytes,1,opt,name=field" json:"field,omitempty"`
		unnamed = `protobuf_oneof:"field"`
	)
	str := scalarShape(reflect.String, "string")
	never := fieldWrite{rule: writeNever}
	always := fieldWrite{rule: writeAlways}
	alwaysZeroIfNil := fieldWrite{rule: writeAlwaysZeroIfNil}
	ifMasked := fieldWrite{rule: writeIfMasked}
	ifMaskedZeroIfNil := fieldWrite{rule: writeIfMaskedZeroIfNil}
	ifNotNil := fieldWrite{rule: writeIfMasked, test: setTestNotNil}
	ifNotEmpty := fieldWrite{rule: writeIfMasked, test: setTestNotEmpty}
	ifNotZero := fieldWrite{rule: writeIfMasked, test: setTestNotZero}

	cases := []struct {
		name       string
		shape      fieldShape
		tag        string
		isRequired bool
		isVariant  bool
		want       fieldWrite
	}{
		{name: "string", shape: str, tag: named, want: ifNotEmpty},
		{name: "bool", shape: scalarShape(reflect.Bool, "bool"), tag: named, want: ifMasked},
		{name: "int32", shape: scalarShape(reflect.Int32, "int32"), tag: named, want: ifNotZero},
		{name: "uint64", shape: scalarShape(reflect.Uint64, "uint64"), tag: named, want: ifNotZero},
		{name: "float32", shape: scalarShape(reflect.Float32, "float32"), tag: named, want: ifNotZero},
		{name: "enum", shape: scalarShape(reflect.Int32, "Status"), tag: named, want: ifNotZero},
		{name: "bytes", shape: fieldShape{kind: shapeBytes}, tag: named, want: ifNotEmpty},
		{name: "slice", shape: sliceShape(str), tag: named, want: ifNotEmpty},
		{name: "map", shape: mapShape(str, str), tag: named, want: ifNotEmpty},
		{name: "message held by value", shape: messageShape("Segment"), tag: named, want: ifMasked},
		{name: "structpb held by value", shape: structpbShape("Struct"), tag: named, want: ifMasked},
		{name: "pointer to a message", shape: pointerShape(messageShape("Segment")), tag: named, want: ifNotNil},
		{name: "pointer to structpb", shape: pointerShape(structpbShape("Value")), tag: named, want: ifNotNil},
		{name: "pointer to a string", shape: pointerShape(str), tag: named, want: ifNotNil},
		{name: "pointer to bytes", shape: pointerShape(fieldShape{kind: shapeBytes}), tag: named, want: ifNotNil},
		{name: "oneof", shape: oneofShape("isHolder_Kind"), tag: unnamed, want: ifNotNil},

		{name: "required string", shape: str, tag: named, isRequired: true, want: always},
		{name: "required bool", shape: scalarShape(reflect.Bool, "bool"), tag: named, isRequired: true, want: always},
		{name: "required number", shape: scalarShape(reflect.Float64, "float64"), tag: named, isRequired: true, want: always},
		{name: "required slice", shape: sliceShape(str), tag: named, isRequired: true, want: always},
		{name: "required message held by value", shape: messageShape("Segment"), tag: named, isRequired: true, want: always},
		{name: "required pointer to a message", shape: pointerShape(messageShape("Segment")), tag: named, isRequired: true, want: alwaysZeroIfNil},
		{name: "required pointer to a string", shape: pointerShape(str), tag: named, isRequired: true, want: alwaysZeroIfNil},
		{name: "required oneof", shape: oneofShape("isHolder_Kind"), tag: unnamed, isRequired: true, want: always},

		{name: "no json name", shape: str, want: never},
		{name: "no json name in a oneof tag", shape: str, tag: unnamed, want: never},
		{name: "required with no json name", shape: str, isRequired: true, want: never},
		{name: "variant with no json name", shape: pointerShape(messageShape("Segment")), isVariant: true, want: never},

		{name: "variant string", shape: str, tag: named, isVariant: true, want: ifMasked},
		{name: "variant number", shape: scalarShape(reflect.Int64, "int64"), tag: named, isVariant: true, want: ifMasked},
		{name: "variant bool", shape: scalarShape(reflect.Bool, "bool"), tag: named, isVariant: true, want: ifMasked},
		{name: "variant bytes", shape: fieldShape{kind: shapeBytes}, tag: named, isVariant: true, want: ifMasked},
		{name: "variant message held by value", shape: messageShape("Segment"), tag: named, isVariant: true, want: ifMasked},
		{name: "variant pointer to a message", shape: pointerShape(messageShape("Segment")), tag: named, isVariant: true, want: ifNotNil},
		{name: "variant pointer to a string", shape: pointerShape(str), tag: named, isVariant: true, want: ifNotNil},
		{name: "required variant string", shape: str, tag: named, isRequired: true, isVariant: true, want: ifMasked},
		{name: "required variant number", shape: scalarShape(reflect.Int64, "int64"), tag: named, isRequired: true, isVariant: true, want: ifMasked},
		{name: "required variant pointer", shape: pointerShape(messageShape("Segment")), tag: named, isRequired: true, isVariant: true, want: ifMaskedZeroIfNil},
		{name: "required variant pointer to a string", shape: pointerShape(str), tag: named, isRequired: true, isVariant: true, want: ifMaskedZeroIfNil},
		{name: "required variant with no json name", shape: pointerShape(messageShape("Segment")), isRequired: true, isVariant: true, want: never},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			policy := stubPolicy{}
			if c.isRequired {
				policy.required = map[string]struct{}{"Holder.Field": {}}
			}
			fi := fieldInfo{name: "Field", tag: reflect.StructTag(c.tag), shape: c.shape}

			if got := decideFieldWrite("Holder", fi, policy, c.isVariant); got != c.want {
				t.Errorf("decideFieldWrite(%s, required=%v, variant=%v) = %+v, want %+v", describeShape(c.shape), c.isRequired, c.isVariant, got, c.want)
			}
		})
	}
}
