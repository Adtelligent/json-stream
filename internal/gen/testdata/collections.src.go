package fixture

import (
	structpb "github.com/golang/protobuf/ptypes/struct"
)

type Holder struct {
	ItemByUint32  map[uint32]*Item            `protobuf:"bytes,1,rep,name=itembyuint32,json=itembyuint32,proto3" json:"itembyuint32,omitempty" protobuf_key:"varint,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
	CountByUint32 map[uint32]int32            `protobuf:"bytes,2,rep,name=countbyuint32,json=countbyuint32,proto3" json:"countbyuint32,omitempty" protobuf_key:"varint,1,opt,name=key,proto3" protobuf_val:"varint,2,opt,name=value,proto3"`
	NameByUint64  map[uint64]string           `protobuf:"bytes,3,rep,name=namebyuint64,json=namebyuint64,proto3" json:"namebyuint64,omitempty" protobuf_key:"varint,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
	Values        []*structpb.Value           `protobuf:"bytes,4,rep,name=values,json=values,proto3" json:"values,omitempty"`
	Structs       []*structpb.Struct          `protobuf:"bytes,5,rep,name=structs,json=structs,proto3" json:"structs,omitempty"`
	ValueByName   map[string]*structpb.Value  `protobuf:"bytes,6,rep,name=valuebyname,json=valuebyname,proto3" json:"valuebyname,omitempty" protobuf_key:"bytes,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
	StructByName  map[string]*structpb.Struct `protobuf:"bytes,7,rep,name=structbyname,json=structbyname,proto3" json:"structbyname,omitempty" protobuf_key:"bytes,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
	NameByFlag    map[bool]string             `protobuf:"bytes,8,rep,name=namebyflag,json=namebyflag,proto3" json:"namebyflag,omitempty" protobuf_key:"varint,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
	ItemByFlag    map[bool]*Item              `protobuf:"bytes,9,rep,name=itembyflag,json=itembyflag,proto3" json:"itembyflag,omitempty" protobuf_key:"varint,1,opt,name=key,proto3" protobuf_val:"bytes,2,opt,name=value,proto3"`
	CountByInt32  map[int32]int32             `protobuf:"bytes,10,rep,name=countbyint32,json=countbyint32,proto3" json:"countbyint32,omitempty" protobuf_key:"varint,1,opt,name=key,proto3" protobuf_val:"varint,2,opt,name=value,proto3"`
}

type Item struct {
	Id string `protobuf:"bytes,1,opt,name=id,json=id,proto3" json:"id,omitempty"`
}
