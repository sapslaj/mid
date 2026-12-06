package cast

import (
	"encoding/base64"
	"reflect"

	"github.com/go-viper/mapstructure/v2"
)

var bytesType = reflect.TypeOf([]byte(nil))

// base64ToBytesHook undoes encoding/json's base64 encoding of []byte.
func base64ToBytesHook(from, to reflect.Type, data any) (any, error) {
	if from.Kind() == reflect.String && to == bytesType {
		return base64.StdEncoding.DecodeString(data.(string))
	}
	return data, nil
}

func AnyToJSONT[T any](input any) (T, error) {
	var result T
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		TagName: "json",
		// match encoding/json's embedded-struct flattening
		Squash: true,
		DecodeHook: mapstructure.ComposeDecodeHookFunc(
			base64ToBytesHook,
			// time.Time and anything else implementing encoding.TextUnmarshaler
			mapstructure.TextUnmarshallerHookFunc(),
		),
		Result: &result,
	})
	if err != nil {
		return result, err
	}
	err = decoder.Decode(input)
	if err != nil {
		return result, err
	}
	return result, nil
}
