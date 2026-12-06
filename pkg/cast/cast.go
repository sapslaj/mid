package cast

import (
	"github.com/go-viper/mapstructure/v2"
)

func AnyToJSONT[T any](input any) (T, error) {
	var result T
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		TagName: "json",
		Result:  &result,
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
