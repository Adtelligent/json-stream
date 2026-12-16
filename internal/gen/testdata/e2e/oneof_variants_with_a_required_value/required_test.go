package fixture

import "testing"

func TestARequiredVariantValueIsWrittenOnlyWhereTheMaskAdmitsIt(t *testing.T) {
	withoutRef := &FieldsLimiter{Fields: map[string]struct{}{"Holder.Name": {}, "Holder.Kind": {}, "Holder.Tail": {}}}
	withRef := &FieldsLimiter{Fields: map[string]struct{}{"Holder.Name": {}, "Holder.Kind": {}, "Holder.Tail": {}, "Holder_Ref.Ref": {}, "Ref.Id": {}}}
	cases := []struct {
		name string
		h    *Holder
		mask FieldsMask
		want string
	}{
		{"a nil value, every field admitted", &Holder{Name: "n", Kind: &Holder_Ref{}, Tail: 1}, FieldsMasksZero, `{"name":"n","ref":null,"tail":1}`},
		{"a nil value the mask admits", &Holder{Name: "n", Kind: &Holder_Ref{}, Tail: 1}, withRef, `{"name":"n","ref":null,"tail":1}`},
		{"a nil value the mask leaves out", &Holder{Name: "n", Kind: &Holder_Ref{}, Tail: 1}, withoutRef, `{"name":"n","tail":1}`},
		{"a value the mask leaves out", &Holder{Name: "n", Kind: &Holder_Ref{Ref: &Ref{Id: "x"}}, Tail: 1}, withoutRef, `{"name":"n","tail":1}`},
		{"a value the mask admits", &Holder{Name: "n", Kind: &Holder_Ref{Ref: &Ref{Id: "x"}}, Tail: 1}, withRef, `{"name":"n","ref":{"id":"x"},"tail":1}`},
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
