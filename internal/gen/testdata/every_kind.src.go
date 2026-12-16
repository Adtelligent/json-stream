package fixture

type Holder struct {
	Int       int                `protobuf:"varint,1,opt,name=int,json=int,proto3" json:"int,omitempty"`
	Int8      int8               `protobuf:"varint,2,opt,name=int8,json=int8,proto3" json:"int8,omitempty"`
	Int16     int16              `protobuf:"varint,3,opt,name=int16,json=int16,proto3" json:"int16,omitempty"`
	Int32     int32              `protobuf:"varint,4,opt,name=int32,json=int32,proto3" json:"int32,omitempty"`
	Int64     int64              `protobuf:"varint,5,opt,name=int64,json=int64,proto3" json:"int64,omitempty"`
	Uint      uint               `protobuf:"varint,6,opt,name=uint,json=uint,proto3" json:"uint,omitempty"`
	Uint8     uint8              `protobuf:"varint,7,opt,name=uint8,json=uint8,proto3" json:"uint8,omitempty"`
	Uint16    uint16             `protobuf:"varint,8,opt,name=uint16,json=uint16,proto3" json:"uint16,omitempty"`
	Uint32    uint32             `protobuf:"varint,9,opt,name=uint32,json=uint32,proto3" json:"uint32,omitempty"`
	Uint64    uint64             `protobuf:"varint,10,opt,name=uint64,json=uint64,proto3" json:"uint64,omitempty"`
	Float32   float32            `protobuf:"fixed32,11,opt,name=float32,json=float32,proto3" json:"float32,omitempty"`
	Float64   float64            `protobuf:"fixed64,12,opt,name=float64,json=float64,proto3" json:"float64,omitempty"`
	Status    Status             `protobuf:"varint,13,opt,name=status,json=status,proto3,enum=fixture.Status" json:"status,omitempty"`
	Text      string             `protobuf:"bytes,14,opt,name=text,json=text,proto3" json:"text,omitempty"`
	Flag      bool               `protobuf:"varint,15,opt,name=flag,json=flag,proto3" json:"flag,omitempty"`
	Raw       []byte             `protobuf:"bytes,16,opt,name=raw,json=raw,proto3" json:"raw,omitempty"`
	Tags      []string           `protobuf:"bytes,17,rep,name=tags,json=tags,proto3" json:"tags,omitempty"`
	Labels    map[string]string  `protobuf:"bytes,18,rep,name=labels,json=labels,proto3" json:"labels,omitempty" protobuf_key:"bytes,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
	Name      *string            `protobuf:"bytes,19,opt,name=name,json=name" json:"name,omitempty"`
	Child     *Child             `protobuf:"bytes,20,opt,name=child,json=child,proto3" json:"child,omitempty"`
	Inline    Child              `protobuf:"bytes,21,opt,name=inline,json=inline,proto3" json:"inline,omitempty"`
	KindOneof isHolder_KindOneof `protobuf_oneof:"kind_oneof"`
	Counts    *map[string]int32  `protobuf:"bytes,23,rep,name=counts,json=counts,proto3" json:"counts,omitempty" protobuf_key:"bytes,1,opt,name=key,proto3" protobuf_val:"varint,2,opt,name=value,proto3"`
}

type Status int32

type Child struct {
	Id string `protobuf:"bytes,1,opt,name=id,json=id,proto3" json:"id,omitempty"`
}

type isHolder_KindOneof interface {
	isHolder_KindOneof()
}

type Holder_Note struct {
	Note string `protobuf:"bytes,22,opt,name=note,json=note,proto3,oneof" json:"note,omitempty"`
}

func (*Holder_Note) isHolder_KindOneof() {}
