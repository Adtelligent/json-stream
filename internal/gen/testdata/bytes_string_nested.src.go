package fixture

type Holder struct {
	Ext  [][]byte          `protobuf:"bytes,1,rep,name=ext,json=ext,proto3" json:"ext,omitempty"`
	Exts map[string][]byte `protobuf:"bytes,2,rep,name=exts,json=exts,proto3" json:"exts,omitempty" protobuf_key:"bytes,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
}
