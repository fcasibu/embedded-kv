package codec

import (
	"encoding/binary"
	"fmt"
)

type DefaultCodec[V any] struct{}

func (DefaultCodec[V]) Encode(value V) ([]byte, error) {
	return binary.Append(nil, binary.BigEndian, value)
}

func (DefaultCodec[V]) Decode(data []byte) (V, error) {
	var value V

	n, err := binary.Decode(data, binary.BigEndian, &value)
	if err != nil {
		return value, err
	}

	if n != len(data) {
		return value, fmt.Errorf("invalid value size")
	}

	return value, nil
}
