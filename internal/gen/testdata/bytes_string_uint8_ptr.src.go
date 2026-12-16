package fixture

type Holder struct {
	Ext *[]uint8 `protobuf:"bytes,1,opt,name=ext,json=ext,proto3" json:"ext,omitempty"`
}
