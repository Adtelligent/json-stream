package fixture

type Holder struct {
	ExtData []byte `protobuf:"bytes,1,opt,name=ext_data,json=extData,proto3" json:"ext_data,omitempty"`
}
