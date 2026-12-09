package ef

type Section struct {
	Name string
	Base int64
	Data []byte
}

type Symbol struct {
	Name    string
	Section string
	Offset  int64
	Defined bool
}
