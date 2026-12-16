package fixture

import (
	"bytes"
	"encoding/json"
	"log"
	"strings"
	"testing"
)

type unknownChannel struct{}

func (*unknownChannel) isRequest_DistributionchannelOneof() {}

func TestMarshalOmitsAnUnknownOneofVariantAndReportsIt(t *testing.T) {
	var logged bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(previous) })

	r := filledRequest()
	r.DistributionchannelOneof = &unknownChannel{}
	got, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	if !json.Valid(got) {
		t.Fatalf("an unknown oneof variant leaves invalid JSON: %s", got)
	}
	r.DistributionchannelOneof = nil
	want, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("an unknown oneof variant is not omitted:\n got %s\nwant %s", got, want)
	}
	if !strings.Contains(logged.String(), "DistributionchannelOneof") {
		t.Errorf("an unknown oneof variant is not reported; the log says %q", logged.String())
	}
}

func TestMarshalOfAOneofWhoseVariantWritesNothingIsValidJSON(t *testing.T) {
	cases := []struct {
		name string
		r    *Request
		mask FieldsMask
	}{
		{
			name: "nil value in the variant",
			r:    &Request{Id: "req-1", DistributionchannelOneof: &Request_Site{}},
			mask: FieldsMasksZero,
		},
		{
			name: "mask leaves out the field of the variant",
			r:    &Request{Id: "req-1", DistributionchannelOneof: &Request_Site{Site: &Site{Id: "site-1"}}},
			mask: &FieldsLimiter{Fields: map[string]struct{}{"Request.Id": {}, "Request.DistributionchannelOneof": {}}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.r.MarshalJSONWithMask(c.mask)
			if err != nil {
				t.Fatal(err)
			}
			if !json.Valid(got) {
				t.Errorf("invalid JSON: %s", got)
			}
		})
	}
}
