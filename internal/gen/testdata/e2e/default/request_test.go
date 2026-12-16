package fixture

import (
	"reflect"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

func filledRequest() *Request {
	return &Request{
		Id:        "req-1",
		Test:      true,
		Tmax:      120,
		Timestamp: 1700000000,
		Auctionid: 5,
		At:        2,
		Cur:       []string{"USD", "EUR"},
		Imp: []*Imp{{
			Id:       "imp-1",
			Bidfloor: 0.25,
			Secure:   1,
			Exp:      300,
			Adm:      "<ad>",
			Ext:      []byte{1, 2, 3},
			Battr:    []int32{3, 8},
			Keywords: map[string]string{"k": "v"},
			Metadata: &structpb.Struct{Fields: map[string]*structpb.Value{"m": structpb.NewStringValue("meta")}},
		}},
		Device: &Device{
			Ua:       "agent",
			Geo:      &Geo{Lat: 50.45, Lon: 30.5, Country: "UKR"},
			Ext:      []byte{4, 5},
			Segments: map[int32]*Segment{7: {Id: "seg", Value: "val"}},
			Val:      structpb.NewNumberValue(42),
		},
		DistributionchannelOneof: &Request_Site{Site: &Site{
			Id:        "site-1",
			Domain:    "example.com",
			Publisher: Publisher{Id: "pub-1", Cat: []string{"IAB1"}},
		}},
	}
}

func requireSameRequest(t *testing.T, got, want *Request) {
	t.Helper()
	if !reflect.DeepEqual(withoutStructpb(got), withoutStructpb(want)) {
		t.Fatalf("requests differ:\n got %+v\nwant %+v", got, want)
	}
	if got.Device != nil && want.Device != nil && !proto.Equal(got.Device.Val, want.Device.Val) {
		t.Fatalf("Device.Val differs: got %v, want %v", got.Device.Val, want.Device.Val)
	}
	for i := range min(len(got.Imp), len(want.Imp)) {
		if got.Imp[i] != nil && want.Imp[i] != nil && !proto.Equal(got.Imp[i].Metadata, want.Imp[i].Metadata) {
			t.Fatalf("Imp[%d].Metadata differs: got %v, want %v", i, got.Imp[i].Metadata, want.Imp[i].Metadata)
		}
	}
}

func withoutStructpb(r *Request) Request {
	c := *r
	if r.Device != nil {
		device := *r.Device
		device.Val = nil
		c.Device = &device
	}
	if r.Imp != nil {
		c.Imp = make([]*Imp, len(r.Imp))
		for i, imp := range r.Imp {
			if imp == nil {
				continue
			}
			stripped := *imp
			stripped.Metadata = nil
			c.Imp[i] = &stripped
		}
	}
	return c
}
