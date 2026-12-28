package fixture

import (
	"bytes"
	"fmt"
	"io"
	"testing"
	"unsafe"
)

type testChange struct {
	action OverlayAction
	value  unsafe.Pointer
}

// testOverlay is keyed by "index path". Touched is always true unless untouched says
// otherwise.
type testOverlay struct {
	changes   map[string]testChange
	untouched map[string]bool
	asked     []string
}

func (o *testOverlay) Touched(index int, path []byte) bool {
	return !o.untouched[fmt.Sprintf("%d %s", index, path)]
}

func (o *testOverlay) Lookup(index int, path []byte) (OverlayAction, unsafe.Pointer) {
	key := fmt.Sprintf("%d %s", index, path)
	o.asked = append(o.asked, key)
	c := o.changes[key]
	return c.action, c.value
}

func setTo[T any](v T) testChange { return testChange{OverlaySet, unsafe.Pointer(&v)} }

var drop = testChange{action: OverlayDrop}

func newRequest() *Request {
	return &Request{
		Id: "r", Tmax: 300, Cur: []string{"USD"},
		Imp:    []*Imp{{Id: "a", Bidfloor: 0.5}, {Id: "b", Bidfloor: 0.7}, {Id: "c"}},
		Device: &Device{Ua: "ua", Geo: &Geo{Country: "UKR"}, Segments: map[int32]*Segment{1: {Id: "s", Value: "v"}}},
		DistributionchannelOneof: &Request_Site{Site: &Site{
			Id: "s", Domain: "d", Publisher: Publisher{Id: "p", Cat: []string{"x"}}}},
	}
}

// check edits a second request by hand: the overlay must write what it marshals to.
func check(t *testing.T, changes map[string]testChange, edit func(*Request)) {
	t.Helper()
	req := newRequest()
	before, err := req.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	edited := newRequest()
	edit(edited)
	want, err := edited.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	req.WriteJSONWithOverlay(&got, &testOverlay{changes: changes})
	if got.String() != string(want) {
		t.Errorf("got  %s\nwant %s", &got, want)
	}

	if after, _ := req.MarshalJSON(); !bytes.Equal(before, after) {
		t.Errorf("the original was modified: %s", after)
	}
}

func TestOverlayNoChanges(t *testing.T) {
	check(t, nil, func(*Request) {})
}

func TestNilOverlay(t *testing.T) {
	req := newRequest()
	want, _ := req.MarshalJSON()
	var got bytes.Buffer
	req.WriteJSONWithOverlay(&got, nil)
	if got.String() != string(want) {
		t.Errorf("got %s, want %s", &got, want)
	}
}

func TestOverlayFields(t *testing.T) {
	check(t, map[string]testChange{
		"-1 Request.Id":                  drop,
		"-1 Request.Tmax":                setTo(int32(500)),
		"-1 Request.Auctionid":           setTo(uint32(7)),
		"-1 Request.Test":                setTo(true),
		"-1 Request.Cur":                 setTo([]string{"EUR", "GBP"}),
		"-1 Request.Device.Geo.Country":  setTo("POL"),
		"-1 Request.Device.Geo.Lat":      setTo(1.5),
		"-1 Request.Device.Segments.Id":  drop,
		"-1 Request.Site.Domain":         setTo("new"),
		"-1 Request.Site.Publisher.Id":   drop,
		"-1 Request.Site.Publisher.Cat":  setTo([]string{"y"}),
		"-1 Request.App.Bundle":          setTo("not an app"),
		"-1 Request.Imp.Id":              setTo("the path of an element starts from its type"),
		"0 Request.Tmax":                 setTo(int32(1)),
		"-1 Imp.Id":                      setTo("not an element"),
		"-1 Request.Device.Segments.Foo": drop,
	}, func(r *Request) {
		r.Id, r.Tmax, r.Auctionid, r.Test, r.Cur = "", 500, 7, true, []string{"EUR", "GBP"}
		r.Device.Geo.Country, r.Device.Geo.Lat = "POL", 1.5
		r.Device.Segments[1].Id = ""
		site := r.DistributionchannelOneof.(*Request_Site).Site
		site.Domain, site.Publisher = "new", Publisher{Cat: []string{"y"}}
	})
}

func TestOverlayElementsHaveTheirOwnChanges(t *testing.T) {
	check(t, map[string]testChange{
		"0 Imp.Bidfloor": setTo(1.5),
		"1 Imp":          drop,
		"2 Imp.Id":       drop,
		"2 Imp.Battr":    setTo([]int32{1, 2}),
	}, func(r *Request) {
		r.Imp[0].Bidfloor = 1.5
		r.Imp[2].Id, r.Imp[2].Battr = "", []int32{1, 2}
		r.Imp = []*Imp{r.Imp[0], r.Imp[2]}
	})
	check(t, map[string]testChange{"0 Imp": drop}, func(r *Request) { r.Imp = r.Imp[1:] })
	check(t, map[string]testChange{"2 Imp": drop}, func(r *Request) { r.Imp = r.Imp[:2] })
	check(t, map[string]testChange{"0 Imp": drop, "1 Imp": drop, "2 Imp": drop}, func(r *Request) { r.Imp = nil })
	check(t, map[string]testChange{"-1 Request.Imp": drop}, func(r *Request) { r.Imp = nil })
}

func TestOverlayDropsMessages(t *testing.T) {
	check(t, map[string]testChange{
		"-1 Request.Device":  drop,
		"-1 Request.Site":    drop,
		"-1 Request.Site.Id": setTo("x"),
	}, func(r *Request) { r.Device, r.DistributionchannelOneof = nil, nil })
	check(t, map[string]testChange{"-1 Request.Device.Geo": drop}, func(r *Request) { r.Device.Geo = nil })
}

func TestOverlayAsksNothingBelowAnUntouchedMessage(t *testing.T) {
	overlay := &testOverlay{untouched: map[string]bool{
		"-1 Request.Imp": true, "-1 Request.Device": true, "-1 Request.Site": true,
	}}
	var got bytes.Buffer
	newRequest().WriteJSONWithOverlay(&got, overlay)
	want, _ := newRequest().MarshalJSON()
	if got.String() != string(want) {
		t.Errorf("got %s, want %s", &got, want)
	}
	if want := 10; len(overlay.asked) != want { // the fields of Request, with the member of the oneof
		t.Errorf("asked about %d fields, want %d: %q", len(overlay.asked), want, overlay.asked)
	}
}

type noOverlay struct{}

func (noOverlay) Touched(int, []byte) bool                           { return true }
func (noOverlay) Lookup(int, []byte) (OverlayAction, unsafe.Pointer) { return OverlayKeep, nil }

func TestOverlayPathsSurviveASmallBuffer(t *testing.T) {
	want := newRequest()
	want.Imp[0].Bidfloor, want.Device.Geo.Country = 1.5, "POL"
	want.DistributionchannelOneof.(*Request_Site).Site.Id = ""
	wantJSON, err := want.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	overlay := &testOverlay{changes: map[string]testChange{
		"0 Imp.Bidfloor":                setTo(1.5),
		"-1 Request.Device.Geo.Country": setTo("POL"),
		"-1 Request.Site.Id":            drop,
	}}
	for spare := range 40 {
		path := append(make([]byte, 0, len("Request")+spare), "Request"...)
		var got bytes.Buffer
		writerequestJSONWithOverlay(&got, newRequest(), overlay, -1, path)
		if got.String() != string(wantJSON) {
			t.Errorf("spare capacity %d: got %s, want %s", spare, &got, wantJSON)
		}
	}
}

func TestOverlayDoesNotAllocate(t *testing.T) {
	req := newRequest()
	req.DistributionchannelOneof = nil // a message held by value escapes; protobuf has none
	if n := testing.AllocsPerRun(200, func() { req.WriteJSONWithOverlay(io.Discard, noOverlay{}) }); n != 0 {
		t.Errorf("%v allocations, want none", n)
	}
}
