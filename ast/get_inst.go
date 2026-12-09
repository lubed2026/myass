package ast

func GetInst(n string)[]InstSpec{
	if inst,ok:= instTable[n];ok{
		return inst
	}
	return nil
}

