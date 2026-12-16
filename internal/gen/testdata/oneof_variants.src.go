package fixture

type Holder struct {
	Name string        `protobuf:"bytes,1,opt,name=name" json:"name,omitempty"`
	Kind isHolder_Kind `protobuf_oneof:"kind"`
	Tail int32         `protobuf:"varint,5,opt,name=tail" json:"tail,omitempty"`
}

type isHolder_Kind interface {
	isHolder_Kind()
}

type Holder_Empty struct{}

type Holder_Num struct {
	Num int32 `protobuf:"varint,2,opt,name=num,oneof" json:"num,omitempty"`
}

type Holder_Raw struct {
	Raw string
}

type Holder_Ref struct {
	Ref *Ref `protobuf:"bytes,4,opt,name=ref,oneof" json:"ref,omitempty"`
}

type Ref struct {
	Id string `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
}

func (*Holder_Empty) isHolder_Kind() {}
func (*Holder_Num) isHolder_Kind()   {}
func (*Holder_Raw) isHolder_Kind()   {}
func (*Holder_Ref) isHolder_Kind()   {}
