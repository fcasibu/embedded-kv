package codec

import (
	"encoding/binary"
	"fmt"
	"reflect"
)

type Codec[V any] interface {
	Encode(value V) ([]byte, error)
	Decode(data []byte) (V, error)
}

func New[V any]() (Codec[V], error) {
	switch reflect.TypeFor[V]().Kind() {
	case reflect.String:
		return StringCodec[V]{}, nil

	default:
		var value V

		if binary.Size(value) < 0 {
			return nil, fmt.Errorf(
				"unsupported key type: %v",
				reflect.TypeFor[V](),
			)
		}

		return DefaultCodec[V]{}, nil
	}
}
