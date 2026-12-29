package fixture

import (
	"testing"
	"unsafe"

	"google.golang.org/protobuf/types/known/structpb"
)

func TestCopyEqualsTheOriginal(t *testing.T) {
	requireSameRequest(t, filledRequest().Copy(), filledRequest())

	var dst Request
	dst.CopyFrom(filledRequest())
	requireSameRequest(t, &dst, filledRequest())
}

func TestCopyIsIndependentOfTheOriginal(t *testing.T) {
	orig := filledRequest()
	c := orig.Copy()

	c.Cur[0] = "GBP"
	c.Imp[0].Ext[0] = 9
	c.Imp[0].Battr[0] = 99
	c.Imp[0].Keywords["k"] = "changed"
	c.Imp[0].Metadata.Fields["m"] = structpb.NewStringValue("changed")
	c.Device.Geo.Country = "POL"
	c.Device.Ext[0] = 9
	c.Device.Segments[7].Value = "changed"
	c.Device.Val.Kind = &structpb.Value_NumberValue{NumberValue: 1}
	site := c.DistributionchannelOneof.(*Request_Site).Site
	site.Domain = "changed.com"
	site.Publisher.Cat[0] = "IAB2"

	requireSameRequest(t, orig, filledRequest())
}

type subtreeSharer struct {
	touchedPath, touchedField string
}

func (s subtreeSharer) Redefine(typ string, path, field []byte, src unsafe.Pointer, dst unsafe.Pointer) RedefineResult {
	return RedefineKeep
}

func (s subtreeSharer) SubtreeTouched(path, field []byte) bool {
	return string(path) == s.touchedPath && string(field) == s.touchedField
}

func TestCopyWithASubtreeSharerSharesWhatNoRuleTouches(t *testing.T) {
	orig := filledRequest()
	c := orig.CopyWithRedefiner(subtreeSharer{touchedPath: "Request", touchedField: "Device"})

	requireSameRequest(t, c, filledRequest())
	if c.Device == orig.Device {
		t.Error("Device is shared with the original although the sharer says a rule touches it")
	}
	if c.Device.Geo != orig.Device.Geo {
		t.Error("Device.Geo is cloned although no rule touches it")
	}
	if &c.Imp[0] != &orig.Imp[0] {
		t.Error("Imp is cloned although no rule touches it")
	}
}

func TestCopyWithARedefinerThatSharesNothingIsDeep(t *testing.T) {
	orig := filledRequest()
	c := orig.CopyWithRedefiner(DefaultFieldsRedefiner)

	if c.Device == orig.Device || c.Device.Geo == orig.Device.Geo || &c.Imp[0] == &orig.Imp[0] || c.Imp[0] == orig.Imp[0] {
		t.Error("a redefiner without SubtreeSharer got a copy that shares a subtree with the original")
	}
}

// creator answers RedefineCreate for the fields in create and writes the strings in set.
type creator struct {
	create map[string]bool
	set    map[string]string
}

func (c creator) Redefine(typ string, path, field []byte, src unsafe.Pointer, dst unsafe.Pointer) RedefineResult {
	key := string(path) + "." + string(field)
	if value, ok := c.set[key]; ok {
		*(*string)(dst) = value
		return RedefineSet
	}
	if c.create[key] {
		return RedefineCreate
	}
	return RedefineKeep
}

func TestCopyCreatesAMessageTheSourceDoesNotHave(t *testing.T) {
	redefiner := creator{
		create: map[string]bool{"Request.Device": true, "Request.Device.Geo": true},
		set:    map[string]string{"Request.Device.Geo.Country": "POL"},
	}

	t.Run("neither the message nor the one above it", func(t *testing.T) {
		orig := &Request{Id: "req-1"}
		c := orig.CopyWithRedefiner(redefiner)
		requireSameRequest(t, c, &Request{Id: "req-1", Device: &Device{Geo: &Geo{Country: "POL"}}})
		requireSameRequest(t, orig, &Request{Id: "req-1"})
	})

	t.Run("only the message", func(t *testing.T) {
		orig := filledRequest()
		orig.Device.Geo = nil
		want := filledRequest()
		want.Device.Geo = &Geo{Country: "POL"}

		c := orig.CopyWithRedefiner(redefiner)
		requireSameRequest(t, c, want)
		if orig.Device.Geo != nil {
			t.Error("the original got the message too")
		}
	})

	t.Run("a message that is there keeps its fields", func(t *testing.T) {
		orig := filledRequest()
		want := filledRequest()
		want.Device.Geo.Country = "POL"

		c := orig.CopyWithRedefiner(redefiner)
		requireSameRequest(t, c, want)
		requireSameRequest(t, orig, filledRequest())
		if c.Device == orig.Device || c.Device.Geo == orig.Device.Geo {
			t.Error("a message the redefiner sets a field in is shared with the original")
		}
	})
}

func TestCreatedMessagesAreIndependentOfEachOther(t *testing.T) {
	redefiner := creator{create: map[string]bool{"Request.Device": true}}
	first := (&Request{}).CopyWithRedefiner(redefiner)
	second := (&Request{}).CopyWithRedefiner(redefiner)
	if first.Device == nil || first.Device == second.Device {
		t.Fatalf("created messages are missing or shared: %p, %p", first.Device, second.Device)
	}

	first.Device.Ua = "changed"
	third := (&Request{}).CopyWithRedefiner(redefiner)
	requireSameRequest(t, second, &Request{Device: &Device{}})
	requireSameRequest(t, third, &Request{Device: &Device{}})
}

func TestAnEmptyOneofStaysEmptyWithoutAOneofFiller(t *testing.T) {
	redefiner := creator{create: map[string]bool{
		"Request.Site": true, "Request.App": true, "Request.Site.Publisher": true,
	}}

	requireSameRequest(t, filledRequest().CopyWithRedefiner(redefiner), filledRequest())

	if c := (&Request{Id: "req-1"}).CopyWithRedefiner(redefiner); c.DistributionchannelOneof != nil {
		t.Errorf("a oneof that holds nothing was filled with %+v", c.DistributionchannelOneof)
	}
	if c := (&Request{Id: "req-1"}).Copy(); c.DistributionchannelOneof != nil {
		t.Errorf("a plain copy filled a oneof that holds nothing with %+v", c.DistributionchannelOneof)
	}
}

// filler is a creator that fills an empty oneof with the members in fill, and leaves out
// the fields in drop.
type filler struct {
	creator
	fill  map[string]bool
	drop  map[string]bool
	asked *[]string
}

func (f filler) Redefine(typ string, path, field []byte, src unsafe.Pointer, dst unsafe.Pointer) RedefineResult {
	if f.drop[string(path)+"."+string(field)] {
		return RedefineDrop
	}
	return f.creator.Redefine(typ, path, field, src, dst)
}

func (f filler) FillOneof(path, member []byte) bool {
	key := string(path) + "." + string(member)
	if f.asked != nil {
		*f.asked = append(*f.asked, key)
	}
	return f.fill[key]
}

// TestAMemberThatIsNotSetCountsAsNothingHeld is about a oneof that holds the wrapper of a
// member whose message is nil, as code that builds a request can leave it. Nothing is
// written for it, so it holds nothing, and a OneofFiller is asked as for an empty oneof.
func TestAMemberThatIsNotSetCountsAsNothingHeld(t *testing.T) {
	set := creator{set: map[string]string{"Request.Site.Id": "site-9", "Request.Site.Publisher.Id": "pub-9", "Request.App.Bundle": "com.app"}}
	site := &Request{Id: "req-1", DistributionchannelOneof: &Request_Site{Site: &Site{Id: "site-9", Publisher: Publisher{Id: "pub-9"}}}}
	app := &Request{Id: "req-1", DistributionchannelOneof: &Request_App{App: &App{Bundle: "com.app"}}}

	for name, held := range map[string]func() isRequest_DistributionchannelOneof{
		"a site that is not set": func() isRequest_DistributionchannelOneof { return &Request_Site{} },
		"an app that is not set": func() isRequest_DistributionchannelOneof { return &Request_App{} },
	} {
		for member, want := range map[string]*Request{"Request.Site": site, "Request.App": app} {
			t.Run(name+", filled with "+member, func(t *testing.T) {
				orig := &Request{Id: "req-1", DistributionchannelOneof: held()}
				c := orig.CopyWithRedefiner(filler{creator: set, fill: map[string]bool{member: true}})
				requireSameRequest(t, c, want)
				requireSameRequest(t, orig, &Request{Id: "req-1", DistributionchannelOneof: held()})
			})
		}

		t.Run(name+", not filled when the filler picks no member", func(t *testing.T) {
			var asked []string
			c := (&Request{DistributionchannelOneof: held()}).CopyWithRedefiner(filler{creator: set, asked: &asked})
			if c.DistributionchannelOneof != nil {
				t.Errorf("got %+v, want a oneof that holds nothing", c.DistributionchannelOneof)
			}
			if len(asked) != 2 {
				t.Errorf("asked about %v, want every member", asked)
			}
		})

		t.Run(name+", left alone without a OneofFiller", func(t *testing.T) {
			orig := &Request{DistributionchannelOneof: held()}
			for _, c := range []*Request{orig.CopyWithRedefiner(set), orig.Copy()} {
				if c.DistributionchannelOneof != nil {
					t.Errorf("got %+v, want a oneof that holds nothing", c.DistributionchannelOneof)
				}
			}
		})
	}

	t.Run("a member that is set is not asked about", func(t *testing.T) {
		var asked []string
		orig := &Request{DistributionchannelOneof: &Request_App{App: &App{Bundle: "old"}}}
		c := orig.CopyWithRedefiner(filler{creator: set, asked: &asked, fill: map[string]bool{"Request.Site": true}})
		requireSameRequest(t, c, &Request{DistributionchannelOneof: &Request_App{App: &App{Bundle: "com.app"}}})
		if len(asked) != 0 {
			t.Errorf("asked about %v, want nothing: the oneof holds a member", asked)
		}
	})
}

func TestAOneofFillerFillsAnEmptyOneof(t *testing.T) {
	set := creator{set: map[string]string{"Request.Site.Id": "site-9", "Request.Site.Publisher.Id": "pub-9", "Request.App.Bundle": "com.app"}}

	t.Run("with a message made from an empty one", func(t *testing.T) {
		orig := &Request{Id: "req-1"}
		c := orig.CopyWithRedefiner(filler{creator: set, fill: map[string]bool{"Request.Site": true}})
		requireSameRequest(t, c, &Request{Id: "req-1", DistributionchannelOneof: &Request_Site{
			Site: &Site{Id: "site-9", Publisher: Publisher{Id: "pub-9"}},
		}})
		requireSameRequest(t, orig, &Request{Id: "req-1"})
	})

	t.Run("with the first member it picks and no other", func(t *testing.T) {
		var asked []string
		c := (&Request{}).CopyWithRedefiner(filler{creator: set, asked: &asked,
			fill: map[string]bool{"Request.Site": true, "Request.App": true}})
		if len(asked) != 1 {
			t.Fatalf("asked about %v, want one member only", asked)
		}
		want := &Request{DistributionchannelOneof: &Request_Site{Site: &Site{Id: "site-9", Publisher: Publisher{Id: "pub-9"}}}}
		if asked[0] == "Request.App" {
			want = &Request{DistributionchannelOneof: &Request_App{App: &App{Bundle: "com.app"}}}
		}
		requireSameRequest(t, c, want)
	})

	t.Run("with the member it picks, whatever comes first", func(t *testing.T) {
		for member, want := range map[string]*Request{
			"Request.Site": {DistributionchannelOneof: &Request_Site{Site: &Site{Id: "site-9", Publisher: Publisher{Id: "pub-9"}}}},
			"Request.App":  {DistributionchannelOneof: &Request_App{App: &App{Bundle: "com.app"}}},
		} {
			c := (&Request{}).CopyWithRedefiner(filler{creator: set, fill: map[string]bool{member: true}})
			requireSameRequest(t, c, want)
		}
	})

	t.Run("not when it picks no member", func(t *testing.T) {
		var asked []string
		c := (&Request{Id: "req-1"}).CopyWithRedefiner(filler{creator: set, asked: &asked})
		requireSameRequest(t, c, &Request{Id: "req-1"})
		if len(asked) != 2 {
			t.Errorf("asked about %v, want both members", asked)
		}
	})

	t.Run("not when the oneof holds a member", func(t *testing.T) {
		var asked []string
		want := filledRequest()
		want.DistributionchannelOneof.(*Request_Site).Site.Id = "site-9"
		want.DistributionchannelOneof.(*Request_Site).Site.Publisher.Id = "pub-9"

		c := filledRequest().CopyWithRedefiner(filler{creator: set, asked: &asked, fill: map[string]bool{"Request.App": true}})
		requireSameRequest(t, c, want)
		if len(asked) != 0 {
			t.Errorf("asked about %v although the oneof holds a member", asked)
		}
	})

	t.Run("not with a member the redefiner drops", func(t *testing.T) {
		c := (&Request{Id: "req-1"}).CopyWithRedefiner(filler{creator: set,
			fill: map[string]bool{"Request.Site": true}, drop: map[string]bool{"Request.Site": true}})
		requireSameRequest(t, c, &Request{Id: "req-1"})
	})
}

func TestMembersAnEmptyOneofIsFilledWithAreIndependentOfEachOther(t *testing.T) {
	redefiner := filler{fill: map[string]bool{"Request.Site": true}}
	first := (&Request{}).CopyWithRedefiner(redefiner)
	second := (&Request{}).CopyWithRedefiner(redefiner)
	firstSite, secondSite := first.DistributionchannelOneof.(*Request_Site), second.DistributionchannelOneof.(*Request_Site)
	if firstSite == secondSite || firstSite.Site == secondSite.Site {
		t.Fatal("two copies share the member they were filled with")
	}

	firstSite.Site.Id = "changed"
	firstSite.Site.Publisher.Cat = append(firstSite.Site.Publisher.Cat, "IAB1")
	third := (&Request{}).CopyWithRedefiner(redefiner)
	empty := &Request{DistributionchannelOneof: &Request_Site{Site: &Site{}}}
	requireSameRequest(t, second, empty)
	requireSameRequest(t, third, empty)
}
