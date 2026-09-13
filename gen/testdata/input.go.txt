package fixture

import (
	structpb "github.com/golang/protobuf/ptypes/struct"
)

// Order is the root message. It covers the field shapes the generator has to treat
// differently: optional scalars, an enum, a repeated scalar, a repeated message, a
// map, a nested message and a oneof.
type Order struct {
	// ChannelOneof holds either a Shop or a Kiosk. A oneof lives in an interface
	// field, which is the case the copy, the type map and the schema walk each have
	// to special-case.
	ChannelOneof isOrder_ChannelOneof
	Id           *string
	Total        *float64
	Quantity     *int32
	Paid         *bool
	Status       *OrderStatus
	Tags         []string
	Codes        []int32
	Items        []*Order_Item
	Labels       map[int32]int32
	Customer     *Order_Customer
	Ext          *structpb.Struct
}

type isOrder_ChannelOneof interface {
	isOrder_ChannelOneof()
}

// Order_Shop wraps a message variant of the oneof.
type Order_Shop struct {
	Shop *Order_Channel
}

// Order_Kiosk wraps a scalar variant. This is the shape whose generated copy used to
// skip the redefiner entirely, leaving the field unreachable by any rule.
type Order_Kiosk struct {
	Kiosk string
}

func (*Order_Shop) isOrder_ChannelOneof()  {}
func (*Order_Kiosk) isOrder_ChannelOneof() {}

type Order_Channel struct {
	Name   *string
	Region *string
}

type Order_Item struct {
	Sku   *string
	Price *float64
}

// Order_Customer is referenced from two places in the tree, so its FieldKey maps to
// more than one path.
type Order_Customer struct {
	Name *string
	Geo  *Order_Geo
}

type Order_Geo struct {
	Country *string
	Lat     *float64
}

type OrderStatus int32
