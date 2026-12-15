package codec

import "reflect"

type StringCodec[V any] struct{}

func (StringCodec[V]) Encode(value V) ([]byte, error) {
	return []byte(reflect.ValueOf(value).String()), nil
}

func (StringCodec[V]) Decode(data []byte) (V, error) {
	var value V
	reflect.ValueOf(&value).Elem().SetString(string(data))
	return value, nil
}
