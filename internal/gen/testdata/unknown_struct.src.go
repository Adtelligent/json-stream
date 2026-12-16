package fixture

type Broken struct {
	Missing *Absent `protobuf:"bytes,1,opt,name=missing,json=missing,proto3" json:"missing,omitempty"`
}
