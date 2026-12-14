package keycodec

import (
	"encoding/binary"
	"fmt"
	"reflect"
)

type KeyCodec[K comparable] interface {
	Encode(key K) ([]byte, error)
	Decode(data []byte) (K, error)
}

func Codec[K comparable]() (KeyCodec[K], error) {
	switch reflect.TypeFor[K]().Kind() {
	case reflect.String:
		return StringCodec[K]{}, nil

	default:
		var key K

		if binary.Size(key) < 0 {
			return nil, fmt.Errorf(
				"unsupported key type: %v",
				reflect.TypeFor[K](),
			)
		}

		return DefaultCodec[K]{}, nil
	}
}
