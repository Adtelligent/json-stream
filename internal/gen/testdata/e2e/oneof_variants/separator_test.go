package fixture

import "testing"

func TestAOneofVariantWritesTheSeparatorOnlyWithItsValue(t *testing.T) {
	maskWithoutNum := &FieldsLimiter{Fields: map[string]struct{}{"Holder.Name": {}, "Holder.Kind": {}, "Holder.Tail": {}}}
	cases := []struct {
		name string
		h    *Holder
		mask FieldsMask
		want string
	}{
		{"a value with no json name", &Holder{Name: "n", Kind: &Holder_Raw{Raw: "r"}, Tail: 1}, FieldsMasksZero, `{"name":"n","tail":1}`},
		{"a value with no json name ahead of every other field", &Holder{Kind: &Holder_Raw{Raw: "r"}, Tail: 1}, FieldsMasksZero, `{"tail":1}`},
		{"a variant with no field", &Holder{Name: "n", Kind: &Holder_Empty{}, Tail: 1}, FieldsMasksZero, `{"name":"n","tail":1}`},
		{"a nil pointer value", &Holder{Name: "n", Kind: &Holder_Ref{}, Tail: 1}, FieldsMasksZero, `{"name":"n","tail":1}`},
		{"a pointer value", &Holder{Name: "n", Kind: &Holder_Ref{Ref: &Ref{Id: "x"}}, Tail: 1}, FieldsMasksZero, `{"name":"n","ref":{"id":"x"},"tail":1}`},
		{"a zero scalar value", &Holder{Name: "n", Kind: &Holder_Num{}, Tail: 1}, FieldsMasksZero, `{"name":"n","num":0,"tail":1}`},
		{"a scalar value the mask leaves out", &Holder{Name: "n", Kind: &Holder_Num{Num: 7}, Tail: 1}, maskWithoutNum, `{"name":"n","tail":1}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.h.MarshalJSONWithMask(c.mask)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}
