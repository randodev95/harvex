package rpc

import "context"

type BlockHeader struct {
	Number     uint64
	Hash       string
	ParentHash string
	Timestamp  uint64
}

type HeadResolver interface {
	SafeHead(ctx context.Context) (uint64, error)
	LatestHead(ctx context.Context) (uint64, error)
}

type BlockReader interface {
	BlockByNumber(ctx context.Context, number uint64) (BlockHeader, error)
}
