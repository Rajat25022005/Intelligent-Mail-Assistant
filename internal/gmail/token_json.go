package gmail

import "encoding/json"

func jsonUnmarshalToken(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
