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

// A null site or app is one the request does not have: it neither fills the oneof nor
// takes the place of the other, whichever comes first.
func TestParsingANullSiteOrAppLeavesTheOther(t *testing.T) {
	site := &Request_Site{Site: &Site{Id: "s"}}
	app := &Request_App{App: &App{Bundle: "b"}}
	for _, tc := range []struct {
		json string
		want isRequest_DistributionchannelOneof
	}{
		{`{"id":"1","site":{"id":"s"},"app":null}`, site},
		{`{"id":"1","app":null,"site":{"id":"s"}}`, site},
		{`{"id":"1","app":{"bundle":"b"},"site":null}`, app},
		{`{"id":"1","site":null,"app":{"bundle":"b"}}`, app},
		{`{"id":"1","site":null}`, nil},
		{`{"id":"1","app":null}`, nil},
		{`{"id":"1","site":null,"app":null}`, nil},
	} {
		var got Request
		if err := UnmarshalJson([]byte(tc.json), &got); err != nil {
			t.Fatalf("%s: %v", tc.json, err)
		}
		requireSameRequest(t, &got, &Request{Id: "1", DistributionchannelOneof: tc.want})
	}
}
