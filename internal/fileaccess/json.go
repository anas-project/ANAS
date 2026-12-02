package fileaccess

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"
)

// decode deliberately rejects the permissive parts of encoding/json: duplicate
// fields, case-insensitive field aliases, missing required values and null.
// It is private to this small fixed contract, not a general schema executor.
func decode(body []byte, destination any) error {
	if len(body) == 0 || len(body) > MaxJSONBytes || !utf8.Valid(body) {
		return fmt.Errorf("%w: JSON size or encoding", ErrInvalid)
	}
	tokens := json.NewDecoder(bytes.NewReader(body))
	tokens.UseNumber()
	if err := uniqueJSON(tokens, 0); err != nil {
		return fmt.Errorf("%w: malformed or duplicate JSON", ErrInvalid)
	}
	if _, err := tokens.Token(); err != io.EOF {
		return fmt.Errorf("%w: trailing JSON", ErrInvalid)
	}
	if err := exactFields(body, reflect.TypeOf(destination)); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("%w: JSON field type", ErrInvalid)
	}
	return nil
}

func uniqueJSON(decoder *json.Decoder, depth int) error {
	if depth > 32 {
		return ErrInvalid
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, container := token.(json.Delim)
	if !container {
		return nil
	}
	switch delimiter {
	case '{':
		seen := map[string]bool{}
		for decoder.More() {
			key, err := decoder.Token()
			name, valid := key.(string)
			if err != nil || !valid || seen[name] {
				return ErrInvalid
			}
			seen[name] = true
			if err := uniqueJSON(decoder, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := uniqueJSON(decoder, depth+1); err != nil {
				return err
			}
		}
	default:
		return ErrInvalid
	}
	_, err = decoder.Token()
	return err
}

// All fields are required unless their JSON tag explicitly says omitempty.
// This matters for read_only:false and device:0: a zero value is allowed, a
// missing field is not. No reflection is used after parsing.
func exactFields(body json.RawMessage, typ reflect.Type) error {
	if bytes.Equal(bytes.TrimSpace(body), []byte("null")) {
		return fmt.Errorf("%w: null JSON field", ErrInvalid)
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	switch typ.Kind() {
	case reflect.Struct:
		var object map[string]json.RawMessage
		if err := json.Unmarshal(body, &object); err != nil {
			return fmt.Errorf("%w: JSON object", ErrInvalid)
		}
		fields := make(map[string]reflect.StructField, typ.NumField())
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			tag := strings.Split(field.Tag.Get("json"), ",")
			if field.PkgPath != "" || tag[0] == "" || tag[0] == "-" {
				continue
			}
			fields[tag[0]] = field
			value, present := object[tag[0]]
			optional := len(tag) == 2 && tag[1] == "omitempty"
			if !present {
				if !optional {
					return fmt.Errorf("%w: missing JSON field %s", ErrInvalid, tag[0])
				}
				continue
			}
			if err := exactFields(value, field.Type); err != nil {
				return err
			}
		}
		for key := range object {
			if _, known := fields[key]; !known {
				return fmt.Errorf("%w: unknown JSON field", ErrInvalid)
			}
		}
	case reflect.Slice:
		var items []json.RawMessage
		if err := json.Unmarshal(body, &items); err != nil {
			return fmt.Errorf("%w: JSON array", ErrInvalid)
		}
		for _, item := range items {
			if err := exactFields(item, typ.Elem()); err != nil {
				return err
			}
		}
	}
	return nil
}
