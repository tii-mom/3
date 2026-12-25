package a9

import "github.com/xssnick/tonutils-go/tvm/cell"

func cellFromBOCForTest(raw []byte) ([]*cell.Cell, error) {
	return cell.FromBOCMultiRoot(raw)
}
