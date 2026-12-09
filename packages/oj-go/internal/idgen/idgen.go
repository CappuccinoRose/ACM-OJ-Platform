// Package idgen 提供 Snowflake 内部编号与 ULID 对外编号。
// 口径见 design.md §0.1 C5：提交内部主键用 Snowflake，对外 public_id 用 ULID。
package idgen

import (
	"crypto/rand"
	"errors"
	"math/big"
	"sync"
	"time"
)

const (
	workerBits  = 10
	sequenceBit = 12
	maxWorker   = int64(1<<workerBits) - 1
	maxSequence = int64(1<<sequenceBit) - 1
	snowEpoch   = int64(1704038400000) // 2024-01-01T00:00:00Z
)

// Snowflake 生成 64 位整数编号；workerId 由环境注入，时钟回拨直接报错。
type Snowflake struct {
	mu       sync.Mutex
	workerID int64
	lastMs   int64
	sequence int64
}

// NewSnowflake 校验 workerId 范围。
func NewSnowflake(workerID int64) (*Snowflake, error) {
	if workerID < 0 || workerID > maxWorker {
		return nil, errors.New("snowflake worker id must be between 0 and 1023")
	}
	return &Snowflake{workerID: workerID}, nil
}

// Next 生成下一个编号。
func (s *Snowflake) Next() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if now < s.lastMs {
		return 0, errors.New("snowflake clock moved backwards")
	}
	if now == s.lastMs {
		s.sequence = (s.sequence + 1) & maxSequence
		if s.sequence == 0 {
			for now <= s.lastMs {
				now = time.Now().UnixMilli()
			}
		}
	} else {
		s.sequence = 0
	}
	s.lastMs = now
	return ((now - snowEpoch) << (workerBits + sequenceBit)) | (s.workerID << sequenceBit) | s.sequence, nil
}

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewULID 生成 26 字符 Crockford Base32 的 ULID（48 位时间 + 80 位随机）。
func NewULID() (string, error) {
	value := make([]byte, 16)
	ms := uint64(time.Now().UnixMilli())
	value[0] = byte(ms >> 40)
	value[1] = byte(ms >> 32)
	value[2] = byte(ms >> 24)
	value[3] = byte(ms >> 16)
	value[4] = byte(ms >> 8)
	value[5] = byte(ms)
	if _, err := rand.Read(value[6:]); err != nil {
		return "", err
	}

	number := new(big.Int).SetBytes(value)
	base := big.NewInt(32)
	mod := new(big.Int)
	chars := make([]byte, 26)
	for i := 25; i >= 0; i-- {
		number.DivMod(number, base, mod)
		chars[i] = crockford[mod.Int64()]
	}
	return string(chars), nil
}
