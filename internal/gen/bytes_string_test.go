package gen

import (
	"strings"
	"testing"
)

type bytesStringShape struct {
	name                string
	fixture             string
	isAllBytesAsStrings bool
	wantBody            string
	wantDecoder         string
	wantPtrCast         string
}

var bytesStringShapes = []bytesStringShape{
	{
		name:                "slice under the global switch",
		fixture:             "bytes_string_slice.src.go",
		isAllBytesAsStrings: true,
		wantBody:            "unsafe.String(unsafe.SliceData(d.Ext), len(d.Ext))",
		wantDecoder:         byteStringDecoderName,
		wantPtrCast:         "*((*[]byte)(ptr))",
	},
	{
		name:                "pointer to slice under the global switch",
		fixture:             "bytes_string_ptr.src.go",
		isAllBytesAsStrings: true,
		wantBody:            "unsafe.String(unsafe.SliceData(*d.Ext), len(*d.Ext))",
		wantDecoder:         bytePtrStringDecoderName,
		wantPtrCast:         "*((**[]byte)(ptr))",
	},
	{
		name:                "uint8 slice under the global switch",
		fixture:             "bytes_string_uint8.src.go",
		isAllBytesAsStrings: true,
		wantBody:            "unsafe.String(unsafe.SliceData(d.Ext), len(d.Ext))",
		wantDecoder:         byteStringDecoderName,
		wantPtrCast:         "*((*[]byte)(ptr))",
	},
	{
		name:                "pointer to uint8 slice under the global switch",
		fixture:             "bytes_string_uint8_ptr.src.go",
		isAllBytesAsStrings: true,
		wantBody:            "unsafe.String(unsafe.SliceData(*d.Ext), len(*d.Ext))",
		wantDecoder:         bytePtrStringDecoderName,
		wantPtrCast:         "*((**[]byte)(ptr))",
	},
	{
		name:                "slice of slices and map of slices under the global switch",
		fixture:             "bytes_string_nested.src.go",
		isAllBytesAsStrings: true,
	},
	{
		name:                "slice the emitter skips for want of a json name",
		fixture:             "bytes_string_untagged.src.go",
		isAllBytesAsStrings: true,
	},
	{
		name:    "slice with the switch off",
		fixture: "bytes_string_slice.src.go",
	},
	{
		name:    "json name that spells out package unsafe",
		fixture: "json_name_names_unsafe.src.go",
	},
}

func (s bytesStringShape) options() Options {
	return Options{
		HasCopyFunctions: true,
		Policy:           NewFieldPolicy(FieldSettings{IsAllBytesAsStrings: s.isAllBytesAsStrings}),
	}
}

func (s bytesStringShape) generate(t *testing.T) Output {
	t.Helper()
	out, err := Generate(loadFixture(t, s.fixture), s.options())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return out
}

func TestUnmarshalReadsBackEveryFieldMarshaledAsAString(t *testing.T) {
	for _, shape := range bytesStringShapes {
		t.Run(shape.name, func(t *testing.T) {
			out := shape.generate(t)
			qtpl := string(out.QTPL)
			if shape.wantBody == "" && strings.Contains(qtpl, "unsafe.String(") {
				t.Errorf("qtpl writes a string for a field the emitter writes no string for\n%s", qtpl)
			}
			if shape.wantBody != "" && !strings.Contains(qtpl, shape.wantBody) {
				t.Errorf("qtpl does not write the field as a string; want it to contain %q\n%s", shape.wantBody, qtpl)
			}

			unmarshal := string(out.Unmarshal)

			for _, decoder := range byteStringDecoders {
				declared := strings.Contains(unmarshal, "type "+decoder.name+" struct{}")
				if want := decoder.name == shape.wantDecoder; declared != want {
					t.Errorf("unmarshal file declares %s = %v; want %v", decoder.name, declared, want)
				}
			}

			if shape.wantDecoder == "" {
				return
			}

			if !strings.Contains(unmarshal, "&"+shape.wantDecoder+"{}") {
				t.Errorf("unmarshal file declares %s but binds no field to it\n%s", shape.wantDecoder, unmarshal)
			}
			if !strings.Contains(unmarshal, shape.wantPtrCast) {
				t.Errorf("%s does not write through %s; a decoder bound at the wrong pointer depth corrupts memory", shape.wantDecoder, shape.wantPtrCast)
			}
		})
	}
}
