package fixture

type Holder struct {
	Id   string   `protobuf:"bytes,1,opt,name=id,json=id,proto3" json:"id,omitempty"`
	Tags []string `protobuf:"bytes,2,rep,name=tags,json=tags,proto3" json:"tags,omitempty"`
}
