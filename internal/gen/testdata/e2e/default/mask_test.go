package fixture

import "testing"

func TestMaskWithOnlyTheIdWritesOnlyTheId(t *testing.T) {
	for _, isTest := range []bool{true, false} {
		r := filledRequest()
		r.Test = isTest

		got, err := r.MarshalJSONWithMask(&FieldsLimiter{Fields: map[string]struct{}{"Request.Id": {}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"id":"req-1"}`; string(got) != want {
			t.Errorf("Test=%v: got %s, want %s", isTest, got, want)
		}
	}
}

func TestMaskThatAdmitsABoolWritesFalse(t *testing.T) {
	r := &Request{Id: "req-1"}

	got, err := r.MarshalJSONWithMask(&FieldsLimiter{Fields: map[string]struct{}{"Request.Id": {}, "Request.Test": {}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"req-1","test":false}`; string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestMaskAloneDecidesWhetherAStructHeldByValueIsWritten(t *testing.T) {
	cases := []struct {
		name  string
		extra []string
		want  string
	}{
		{name: "admitted while empty", extra: []string{"Site.Publisher"}, want: `{"site":{"publisher":{}}}`},
		{name: "left out", want: `{"site":{}}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fields := map[string]struct{}{"Request.DistributionchannelOneof": {}, "Request_Site.Site": {}}
			for _, f := range c.extra {
				fields[f] = struct{}{}
			}
			r := &Request{DistributionchannelOneof: &Request_Site{Site: &Site{}}}

			got, err := r.MarshalJSONWithMask(&FieldsLimiter{Fields: fields})
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}
