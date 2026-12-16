package fixture

import (
	"encoding/json"
	"testing"
)

func TestRequiredFieldsAreWrittenWhateverTheMaskAndTheValue(t *testing.T) {
	cases := []struct {
		name   string
		fields map[string]struct{}
		r      *Request
		want   string
	}{
		{
			name:   "zero values under a mask that admits nothing",
			fields: map[string]struct{}{},
			r:      &Request{},
			want:   `{"test":false,"tmax":0,"device":null}`,
		},
		{
			name:   "set values under a mask that admits nothing",
			fields: map[string]struct{}{},
			r:      &Request{Id: "req-1", Test: true, Tmax: 120, Device: &Device{Ua: "agent"}},
			want:   `{"test":true,"tmax":120,"device":{}}`,
		},
		{
			name:   "a required number inside an admitted message",
			fields: map[string]struct{}{"Request.Imp": {}},
			r:      &Request{Imp: []*Imp{{Id: "imp-1"}}},
			want:   `{"test":false,"tmax":0,"imp":[{"bidfloor":0}],"device":null}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.r.MarshalJSONWithMask(&FieldsLimiter{Fields: c.fields})
			if err != nil {
				t.Fatal(err)
			}
			if !json.Valid(got) {
				t.Fatalf("invalid JSON: %s", got)
			}
			if string(got) != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}
