package fixture

type Node struct {
	Id    *string `protobuf:"bytes,1,opt,name=id" json:"id,omitempty"`
	Child *Node   `protobuf:"bytes,2,opt,name=child" json:"child,omitempty"`
}
