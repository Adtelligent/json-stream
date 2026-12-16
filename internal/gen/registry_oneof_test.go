package gen

import (
	"reflect"
	"slices"
	"testing"
)

const oneofRegistrySource = `package p

type isRequest_Channel interface{ isRequest_Channel() }

type isBid_Kind interface{ isBid_Kind() }

type Request struct {
	Id      string            ` + "`" + `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"` + "`" + `
	Channel isRequest_Channel ` + "`" + `protobuf_oneof:"channel"` + "`" + `
}

type Bid struct {
	Kind isBid_Kind ` + "`" + `protobuf_oneof:"kind"` + "`" + `
}

type Request_Site struct {
	Site *Site ` + "`" + `protobuf:"bytes,2,opt,name=site,oneof" json:"site,omitempty"` + "`" + `
}

type Request_App struct {
	App *App ` + "`" + `protobuf:"bytes,3,opt,name=app,json=application,oneof" json:"app,omitempty"` + "`" + `
}

type Request_Empty struct{}

type Bid_Price struct {
	Price float64 ` + "`" + `protobuf:"fixed64,1,opt,name=price,oneof" json:"price,omitempty"` + "`" + `
}

type Site struct{ Id string }
type App struct{ Id string }

func (*Request_Site) isRequest_Channel()  {}
func (*Request_Empty) isRequest_Channel() {}
func (*Request_App) isRequest_Channel()   {}
func (*Bid_Price) isBid_Kind()            {}
`

type variantSummary struct {
	wrapper  string
	value    string
	jsonName string
	hasValue bool
}

func summariseVariants(o oneofInfo) []variantSummary {
	var got []variantSummary
	for _, v := range o.variantsInOrder() {
		got = append(got, variantSummary{wrapper: v.wrapper, value: v.value.name, jsonName: v.jsonName, hasValue: v.hasValue})
	}
	return got
}

func TestRegistryHoldsEachOneofWithItsVariants(t *testing.T) {
	reg, err := buildRegistryFromAST([]byte(oneofRegistrySource))
	if err != nil {
		t.Fatalf("buildRegistryFromAST: %v", err)
	}

	cases := []struct {
		iface string
		want  []variantSummary
	}{
		{
			iface: "isRequest_Channel",
			want: []variantSummary{
				{wrapper: "Request_App", value: "App", jsonName: "application", hasValue: true},
				{wrapper: "Request_Empty"},
				{wrapper: "Request_Site", value: "Site", jsonName: "site", hasValue: true},
			},
		},
		{
			iface: "isBid_Kind",
			want: []variantSummary{
				{wrapper: "Bid_Price", value: "Price", jsonName: "price", hasValue: true},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.iface, func(t *testing.T) {
			o := reg.oneofOf(c.iface)
			if o.iface != c.iface {
				t.Errorf("oneof of %s names the interface %q", c.iface, o.iface)
			}
			if got := summariseVariants(o); !reflect.DeepEqual(got, c.want) {
				t.Errorf("variants of %s:\n got %+v\nwant %+v", c.iface, got, c.want)
			}
		})
	}
}

func TestRegistryListsOneofsInTheOrderOfTheMessagesHoldingThem(t *testing.T) {
	reg, err := buildRegistryFromAST([]byte(oneofRegistrySource))
	if err != nil {
		t.Fatalf("buildRegistryFromAST: %v", err)
	}

	var got []string
	for o := range reg.oneofsInOrder() {
		got = append(got, o.iface)
	}
	assertOrder(t, "oneofs", []string{"isBid_Kind", "isRequest_Channel"}, got)
}

func TestRegistryAnswersWhetherAStructIsAOneofVariant(t *testing.T) {
	reg, err := buildRegistryFromAST([]byte(oneofRegistrySource))
	if err != nil {
		t.Fatalf("buildRegistryFromAST: %v", err)
	}

	var variants []string
	for name := range reg.structNames() {
		if reg.isVariant(name) {
			variants = append(variants, name)
		}
	}
	want := []string{"Bid_Price", "Request_App", "Request_Empty", "Request_Site"}
	if !slices.Equal(variants, want) {
		t.Errorf("variants: got %v, want %v", variants, want)
	}
}
