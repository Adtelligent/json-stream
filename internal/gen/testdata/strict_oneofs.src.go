package fixture

type Request struct {
	Id      string            `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
	Channel isRequest_Channel `protobuf_oneof:"channel"`
	Bid     *Bid              `protobuf:"bytes,4,opt,name=bid" json:"bid,omitempty"`
	Assets  []*Asset          `protobuf:"bytes,5,rep,name=assets" json:"assets,omitempty"`
}

type isRequest_Channel interface {
	isRequest_Channel()
}

type Request_Site struct {
	Site *Site `protobuf:"bytes,2,opt,name=site,oneof" json:"site,omitempty"`
}

type Request_App struct {
	App *App `protobuf:"bytes,3,opt,name=app,oneof" json:"app,omitempty"`
}

func (*Request_Site) isRequest_Channel() {}
func (*Request_App) isRequest_Channel()  {}

type Site struct {
	Id string `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
}

type App struct {
	Id string `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
}

type Bid struct {
	Id     string       `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
	Markup isBid_Markup `protobuf_oneof:"markup"`
}

type isBid_Markup interface {
	isBid_Markup()
}

type Bid_Adm struct {
	Adm string `protobuf:"bytes,2,opt,name=adm,oneof" json:"adm,omitempty"`
}

type Bid_Native struct {
	Native *Native `protobuf:"bytes,3,opt,name=native,oneof" json:"native,omitempty"`
}

func (*Bid_Adm) isBid_Markup()    {}
func (*Bid_Native) isBid_Markup() {}

type Native struct {
	Ver string `protobuf:"bytes,1,opt,name=ver" json:"ver,omitempty"`
}

type Asset struct {
	Id   int32        `protobuf:"varint,1,opt,name=id" json:"id,omitempty"`
	Kind isAsset_Kind `protobuf_oneof:"kind"`
}

type isAsset_Kind interface {
	isAsset_Kind()
}

type Asset_Title struct {
	Title *Title `protobuf:"bytes,2,opt,name=title,oneof" json:"title,omitempty"`
}

type Asset_Num struct {
	Num int32 `protobuf:"varint,3,opt,name=num,oneof" json:"num,omitempty"`
}

type Asset_Text struct {
	Text string `protobuf:"bytes,4,opt,name=text,oneof" json:"text,omitempty"`
}

func (*Asset_Title) isAsset_Kind() {}
func (*Asset_Num) isAsset_Kind()   {}
func (*Asset_Text) isAsset_Kind()  {}

type Title struct {
	Len int32 `protobuf:"varint,1,opt,name=len" json:"len,omitempty"`
}
