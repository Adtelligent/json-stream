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
