package redis

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
)

func Marshal(value interface{}) ([]byte, error) {
	if bytes, ok := value.([]byte); ok {
		return bytes, nil
	}

	switch v := reflect.ValueOf(value); v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return []byte(strconv.FormatInt(v.Int(), 10)), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return []byte(strconv.FormatUint(v.Uint(), 10)), nil
	case reflect.String:
		return []byte(v.String()), nil
	case reflect.Map:
	}
	k, err := json.Marshal(value)
	return k, err
}

func Unmarshal(data []byte, ptr any) error {
	v := reflect.ValueOf(ptr)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return fmt.Errorf("destination must be a non-nil pointer")
	}
	if dest, ok := ptr.(*[]byte); ok {
		*dest = data
		return nil
	}
	p := v.Elem()
	switch p.Kind() {
	case reflect.String:
		p.SetString(string(data))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(string(data), 10, p.Type().Bits())
		if err != nil {
			return err
		}
		p.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(string(data), 10, p.Type().Bits())
		if err != nil {
			return err
		}
		p.SetUint(n)
	default:
		return json.Unmarshal(data, ptr)
	}
	return nil
}
