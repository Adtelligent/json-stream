package fixture

import (
	structpb "github.com/golang/protobuf/ptypes/struct"
)

type AuctionType int32

type Geo struct {
	Lat     float64 `protobuf:"fixed64,1,opt,name=lat" json:"lat,omitempty"`
	Lon     float32 `protobuf:"fixed32,2,opt,name=lon" json:"lon,omitempty"`
	Country string  `protobuf:"bytes,3,opt,name=country" json:"country,omitempty"`
}

type Publisher struct {
	Id  string   `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
	Cat []string `protobuf:"bytes,2,rep,name=cat" json:"cat,omitempty"`
}

type Segment struct {
	Id    string `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
	Value string `protobuf:"bytes,2,opt,name=value" json:"value,omitempty"`
}

type Site struct {
	Id        string    `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
	Domain    string    `protobuf:"bytes,2,opt,name=domain" json:"domain,omitempty"`
	Publisher Publisher `protobuf:"bytes,3,opt,name=publisher" json:"publisher,omitempty"`
}

type App struct {
	Bundle string `protobuf:"bytes,1,opt,name=bundle" json:"bundle,omitempty"`
	Paid   bool   `protobuf:"varint,2,opt,name=paid" json:"paid,omitempty"`
}

type Device struct {
	Ua       string             `protobuf:"bytes,1,opt,name=ua" json:"ua,omitempty"`
	Geo      *Geo               `protobuf:"bytes,2,opt,name=geo" json:"geo,omitempty"`
	Ext      []byte             `protobuf:"bytes,3,opt,name=ext" json:"ext,omitempty"`
	Segments map[int32]*Segment `protobuf:"bytes,4,rep,name=segments" json:"segments,omitempty"`
	Val      *structpb.Value    `protobuf:"bytes,5,opt,name=val" json:"val,omitempty"`
}

type Imp struct {
	Id       string            `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
	Bidfloor float64           `protobuf:"fixed64,2,opt,name=bidfloor" json:"bidfloor,omitempty"`
	Secure   int32             `protobuf:"varint,3,opt,name=secure" json:"secure,omitempty"`
	Exp      int64             `protobuf:"varint,4,opt,name=exp" json:"exp,omitempty"`
	Adm      string            `protobuf:"bytes,5,opt,name=adm" json:"adm,omitempty"`
	Ext      []byte            `protobuf:"bytes,6,opt,name=ext" json:"ext,omitempty"`
	Battr    []int32           `protobuf:"varint,7,rep,name=battr" json:"battr,omitempty"`
	Keywords map[string]string `protobuf:"bytes,8,rep,name=keywords" json:"keywords,omitempty"`
	Metadata *structpb.Struct  `protobuf:"bytes,9,opt,name=metadata" json:"metadata,omitempty"`
}

type Request struct {
	Id                       string                             `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
	Test                     bool                               `protobuf:"varint,2,opt,name=test" json:"test,omitempty"`
	Tmax                     int32                              `protobuf:"varint,3,opt,name=tmax" json:"tmax,omitempty"`
	Timestamp                int64                              `protobuf:"varint,4,opt,name=timestamp" json:"timestamp,omitempty"`
	Auctionid                uint32                             `protobuf:"varint,5,opt,name=auctionid" json:"auctionid,omitempty"`
	At                       AuctionType                        `protobuf:"varint,6,opt,name=at" json:"at,omitempty"`
	Cur                      []string                           `protobuf:"bytes,7,rep,name=cur" json:"cur,omitempty"`
	Imp                      []*Imp                             `protobuf:"bytes,8,rep,name=imp" json:"imp,omitempty"`
	Device                   *Device                            `protobuf:"bytes,9,opt,name=device" json:"device,omitempty"`
	DistributionchannelOneof isRequest_DistributionchannelOneof `protobuf_oneof:"distributionchannel_oneof"`
}

type isRequest_DistributionchannelOneof interface {
	isRequest_DistributionchannelOneof()
}

type Request_Site struct {
	Site *Site `protobuf:"bytes,10,opt,name=site,oneof" json:"site,omitempty"`
}

type Request_App struct {
	App *App `protobuf:"bytes,11,opt,name=app,oneof" json:"app,omitempty"`
}

func (*Request_App) isRequest_DistributionchannelOneof() {}

func (*Request_Site) isRequest_DistributionchannelOneof() {}
