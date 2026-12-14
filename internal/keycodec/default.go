package keycodec

import (
	"encoding/binary"
	"fmt"
)

type DefaultCodec[K comparable] struct{}

func (DefaultCodec[K]) Encode(key K) ([]byte, error) {
	return binary.Append(nil, binary.BigEndian, key)
}

func (DefaultCodec[K]) Decode(data []byte) (K, error) {
	var key K

	n, err := binary.Decode(data, binary.BigEndian, &key)
	if err != nil {
		return key, err
	}

	if n != len(data) {
		return key, fmt.Errorf("invalid key size")
	}

	return key, nil
}
