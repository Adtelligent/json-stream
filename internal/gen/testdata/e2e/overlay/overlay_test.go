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

var (
	drop   = testChange{action: OverlayDrop}
	create = testChange{action: OverlayCreate}
)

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
	checkFrom(t, newRequest, changes, edit)
}

// checkFrom is check for the request newRequest returns.
func checkFrom(t *testing.T, newRequest func() *Request, changes map[string]testChange, edit func(*Request)) {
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

func TestOverlayCreatesAMessageThatIsNotSet(t *testing.T) {
	changes := map[string]testChange{
		"-1 Request.Device":             create,
		"-1 Request.Device.Geo":         create,
		"-1 Request.Device.Geo.Country": setTo("POL"),
	}
	without := func(remove func(*Request)) func() *Request {
		return func() *Request {
			r := newRequest()
			remove(r)
			return r
		}
	}

	// A message that is set keeps its fields.
	check(t, changes, func(r *Request) { r.Device.Geo.Country = "POL" })
	checkFrom(t, without(func(r *Request) { r.Device.Geo = nil }), changes,
		func(r *Request) { r.Device.Geo = &Geo{Country: "POL"} })
	checkFrom(t, without(func(r *Request) { r.Device = nil }), changes,
		func(r *Request) { r.Device = &Device{Geo: &Geo{Country: "POL"}} })

	// Nothing is asked below a message that is not set and not created.
	delete(changes, "-1 Request.Device")
	checkFrom(t, without(func(r *Request) { r.Device = nil }), changes, func(*Request) {})
}

func TestAnEmptyOneofStaysEmptyWithoutAnOverlayOneofFiller(t *testing.T) {
	changes := map[string]testChange{
		"-1 Request.Site":           create,
		"-1 Request.App":            create,
		"-1 Request.Site.Publisher": create,
		"-1 Request.Site.Id":        setTo("new"),
		"-1 Request.Id":             create,
		"-1 Request.Imp":            create,
		"0 Imp":                     create,
	}
	check(t, changes, func(r *Request) { r.DistributionchannelOneof.(*Request_Site).Site.Id = "new" })
	checkFrom(t, withoutChannel, changes, func(*Request) {})
}

func withoutChannel() *Request {
	r := newRequest()
	r.DistributionchannelOneof = nil
	return r
}

// fillingOverlay is a testOverlay that fills an empty oneof with the members in fill.
type fillingOverlay struct {
	testOverlay
	fill        map[string]bool
	askedToFill []string
}

func (o *fillingOverlay) FillOneof(index int, path []byte) bool {
	key := fmt.Sprintf("%d %s", index, path)
	o.askedToFill = append(o.askedToFill, key)
	return o.fill[key]
}

func writeFilled(t *testing.T, req *Request, overlay *fillingOverlay) string {
	t.Helper()
	before, err := req.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	req.WriteJSONWithOverlay(&got, overlay)
	if after, _ := req.MarshalJSON(); !bytes.Equal(before, after) {
		t.Errorf("the original was modified: %s", after)
	}
	return got.String()
}

func marshalled(t *testing.T, req *Request) string {
	t.Helper()
	want, err := req.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(want)
}

func TestAnOverlayOneofFillerFillsAnEmptyOneof(t *testing.T) {
	changes := map[string]testChange{
		"-1 Request.Site.Id":           setTo("site-9"),
		"-1 Request.Site.Publisher.Id": setTo("pub-9"),
		"-1 Request.App.Bundle":        setTo("com.app"),
	}
	withSite := func(r *Request) {
		r.DistributionchannelOneof = &Request_Site{Site: &Site{Id: "site-9", Publisher: Publisher{Id: "pub-9"}}}
	}
	withApp := func(r *Request) { r.DistributionchannelOneof = &Request_App{App: &App{Bundle: "com.app"}} }

	for member, edit := range map[string]func(*Request){"-1 Request.Site": withSite, "-1 Request.App": withApp} {
		t.Run("with "+member, func(t *testing.T) {
			want := withoutChannel()
			edit(want)
			overlay := &fillingOverlay{testOverlay: testOverlay{changes: changes}, fill: map[string]bool{member: true}}
			if got := writeFilled(t, withoutChannel(), overlay); got != marshalled(t, want) {
				t.Errorf("got  %s\nwant %s", got, marshalled(t, want))
			}
		})
	}

	t.Run("with the first member it picks and no other", func(t *testing.T) {
		overlay := &fillingOverlay{testOverlay: testOverlay{changes: changes},
			fill: map[string]bool{"-1 Request.Site": true, "-1 Request.App": true}}
		got := writeFilled(t, withoutChannel(), overlay)
		if len(overlay.askedToFill) != 1 {
			t.Fatalf("asked about %v, want one member only", overlay.askedToFill)
		}
		want := withoutChannel()
		if overlay.askedToFill[0] == "-1 Request.Site" {
			withSite(want)
		} else {
			withApp(want)
		}
		if got != marshalled(t, want) {
			t.Errorf("got  %s\nwant %s", got, marshalled(t, want))
		}
	})

	t.Run("not when it picks no member", func(t *testing.T) {
		overlay := &fillingOverlay{testOverlay: testOverlay{changes: changes}}
		if got, want := writeFilled(t, withoutChannel(), overlay), marshalled(t, withoutChannel()); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
		if len(overlay.askedToFill) != 2 {
			t.Errorf("asked about %v, want both members", overlay.askedToFill)
		}
	})

	t.Run("not when the oneof holds a member", func(t *testing.T) {
		overlay := &fillingOverlay{testOverlay: testOverlay{changes: changes}, fill: map[string]bool{"-1 Request.App": true}}
		want := newRequest()
		want.DistributionchannelOneof.(*Request_Site).Site.Id = "site-9"
		want.DistributionchannelOneof.(*Request_Site).Site.Publisher.Id = "pub-9"
		if got := writeFilled(t, newRequest(), overlay); got != marshalled(t, want) {
			t.Errorf("got  %s\nwant %s", got, marshalled(t, want))
		}
		if len(overlay.askedToFill) != 0 {
			t.Errorf("asked about %v although the oneof holds a member", overlay.askedToFill)
		}
	})

	t.Run("not with a member the overlay drops", func(t *testing.T) {
		dropped := map[string]testChange{"-1 Request.Site": {action: OverlayDrop}}
		overlay := &fillingOverlay{testOverlay: testOverlay{changes: dropped}, fill: map[string]bool{"-1 Request.Site": true}}
		if got, want := writeFilled(t, withoutChannel(), overlay), marshalled(t, withoutChannel()); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	})
}

// TestAMemberThatIsNotSetCountsAsNothingHeld is about a oneof that holds the wrapper of a
// member whose message is nil, as code that builds a request can leave it. Nothing is
// written for it, so an OverlayOneofFiller is asked as for a oneof that holds nothing.
func TestAMemberThatIsNotSetCountsAsNothingHeld(t *testing.T) {
	changes := map[string]testChange{
		"-1 Request.Site.Id":           setTo("site-9"),
		"-1 Request.Site.Publisher.Id": setTo("pub-9"),
		"-1 Request.App.Bundle":        setTo("com.app"),
	}
	withSite := func(r *Request) {
		r.DistributionchannelOneof = &Request_Site{Site: &Site{Id: "site-9", Publisher: Publisher{Id: "pub-9"}}}
	}
	withApp := func(r *Request) { r.DistributionchannelOneof = &Request_App{App: &App{Bundle: "com.app"}} }

	for name, held := range map[string]func() isRequest_DistributionchannelOneof{
		"a site that is not set": func() isRequest_DistributionchannelOneof { return &Request_Site{} },
		"an app that is not set": func() isRequest_DistributionchannelOneof { return &Request_App{} },
	} {
		notSet := func() *Request {
			r := newRequest()
			r.DistributionchannelOneof = held()
			return r
		}
		for member, edit := range map[string]func(*Request){"-1 Request.Site": withSite, "-1 Request.App": withApp} {
			t.Run(name+", filled with "+member, func(t *testing.T) {
				want := withoutChannel()
				edit(want)
				overlay := &fillingOverlay{testOverlay: testOverlay{changes: changes}, fill: map[string]bool{member: true}}
				if got := writeFilled(t, notSet(), overlay); got != marshalled(t, want) {
					t.Errorf("got  %s\nwant %s", got, marshalled(t, want))
				}
			})
		}

		t.Run(name+", not filled when the filler picks no member", func(t *testing.T) {
			overlay := &fillingOverlay{testOverlay: testOverlay{changes: changes}}
			if got := writeFilled(t, notSet(), overlay); got != marshalled(t, withoutChannel()) {
				t.Errorf("got  %s\nwant %s", got, marshalled(t, withoutChannel()))
			}
			if len(overlay.askedToFill) != 2 {
				t.Errorf("asked about %v, want every member", overlay.askedToFill)
			}
		})

		t.Run(name+", left alone without an OverlayOneofFiller", func(t *testing.T) {
			checkFrom(t, notSet, changes, func(*Request) {})
		})
	}

	t.Run("a member that is set is not asked about", func(t *testing.T) {
		overlay := &fillingOverlay{testOverlay: testOverlay{changes: changes}, fill: map[string]bool{"-1 Request.App": true}}
		want := newRequest()
		site := want.DistributionchannelOneof.(*Request_Site).Site
		site.Id, site.Publisher.Id = "site-9", "pub-9"
		if got := writeFilled(t, newRequest(), overlay); got != marshalled(t, want) {
			t.Errorf("got  %s\nwant %s", got, marshalled(t, want))
		}
		if len(overlay.askedToFill) != 0 {
			t.Errorf("asked about %v, want nothing: the oneof holds a member", overlay.askedToFill)
		}
	})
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

type createAll struct{}

func (createAll) Touched(int, []byte) bool                           { return true }
func (createAll) Lookup(int, []byte) (OverlayAction, unsafe.Pointer) { return OverlayCreate, nil }

func TestOverlayDoesNotAllocate(t *testing.T) {
	req := newRequest()
	req.DistributionchannelOneof = nil // a message held by value escapes; protobuf has none
	if n := testing.AllocsPerRun(200, func() { req.WriteJSONWithOverlay(io.Discard, noOverlay{}) }); n != 0 {
		t.Errorf("%v allocations, want none", n)
	}

	var got bytes.Buffer
	req = &Request{Id: "r"}
	req.WriteJSONWithOverlay(&got, createAll{})
	if want := `{"id":"r","test":false,"tmax":0,"device":{"geo":{}}}`; got.String() != want {
		t.Fatalf("got %s, want %s", &got, want)
	}
	if n := testing.AllocsPerRun(200, func() { req.WriteJSONWithOverlay(io.Discard, createAll{}) }); n != 0 {
		t.Errorf("%v allocations when messages are created, want none", n)
	}

	got.Reset()
	req.WriteJSONWithOverlay(&got, fillAll{})
	// App.Paid is required, so the app the oneof is filled with has it as well.
	if want := `{"id":"r","test":false,"tmax":0,"device":{"geo":{}},"app":{"paid":false}}`; got.String() != want {
		t.Fatalf("got %s, want %s", &got, want)
	}
	if n := testing.AllocsPerRun(200, func() { req.WriteJSONWithOverlay(io.Discard, fillAll{}) }); n != 0 {
		t.Errorf("%v allocations when a oneof is filled, want none", n)
	}
}

// fillAll fills an empty oneof with the member that is not held by value: such a message
// escapes, and protobuf has none.
type fillAll struct{ createAll }

func (fillAll) FillOneof(_ int, path []byte) bool { return string(path) == "Request.App" }
