package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

// PatchConfig applies a JSON Merge Patch to the current configuration and
// decodes the result with the same field rules as the full configuration API.
// Objects merge recursively, arrays and scalars replace their previous value,
// and a null object member removes that member.
func PatchConfig(current Config, patch []byte) (Config, error) {
	trimmed := bytes.TrimSpace(patch)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return Config{}, errors.New("config patch must be a JSON object")
	}

	// Validate the patch shape on its own so unknown fields are rejected even
	// when their value is null and would disappear during a merge.
	var patchShape Config
	shapeDecoder := json.NewDecoder(bytes.NewReader(trimmed))
	shapeDecoder.DisallowUnknownFields()
	if err := decodeSingleJSON(shapeDecoder, &patchShape); err != nil {
		return Config{}, err
	}

	var base map[string]any
	baseJSON, err := json.Marshal(current)
	if err != nil {
		return Config{}, fmt.Errorf("marshal current config: %w", err)
	}
	if err := decodeJSONObject(baseJSON, &base); err != nil {
		return Config{}, err
	}
	var changes map[string]any
	if err := decodeJSONObject(trimmed, &changes); err != nil {
		return Config{}, err
	}
	// encoding/json matches field names case-insensitively and accepts any key
	// in a map-typed config field. Validate exact JSON names before applying the
	// patch so a misspelled or differently cased entry cannot become a no-op.
	if err := validatePatchKeys(changes, reflect.TypeOf(Config{})); err != nil {
		return Config{}, err
	}
	mergedJSON, err := json.Marshal(mergeJSON(base, changes))
	if err != nil {
		return Config{}, fmt.Errorf("marshal patched config: %w", err)
	}
	var next Config
	decoder := json.NewDecoder(bytes.NewReader(mergedJSON))
	decoder.DisallowUnknownFields()
	if err := decodeSingleJSON(decoder, &next); err != nil {
		return Config{}, err
	}
	normalizeCollections(&next)
	next.PreserveMaskedSecrets(current)
	return next, nil
}

func decodeSingleJSON(decoder *json.Decoder, target any) error {
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return errors.New("config patch contains trailing data")
		}
		return err
	}
	return nil
}

func decodeJSONObject(data []byte, target *map[string]any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decodeSingleJSON(decoder, target); err != nil {
		return err
	}
	if *target == nil {
		return errors.New("config patch must be a JSON object")
	}
	return nil
}

func validatePatchKeys(value any, valueType reflect.Type) error {
	if value == nil {
		return nil
	}
	for valueType.Kind() == reflect.Pointer {
		valueType = valueType.Elem()
	}
	switch valueType.Kind() {
	case reflect.Struct:
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		for key, child := range object {
			field, ok := jsonField(valueType, key)
			if !ok {
				return fmt.Errorf("json: unknown field %q", key)
			}
			if err := validatePatchKeys(child, field.Type); err != nil {
				return err
			}
		}
	case reflect.Map:
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		for key, child := range object {
			if err := validateMapKey(valueType, key); err != nil {
				return err
			}
			if err := validatePatchKeys(child, valueType.Elem()); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		items, ok := value.([]any)
		if !ok {
			return nil
		}
		for _, child := range items {
			if err := validatePatchKeys(child, valueType.Elem()); err != nil {
				return err
			}
		}
	}
	return nil
}

func jsonField(valueType reflect.Type, key string) (reflect.StructField, bool) {
	for i := 0; i < valueType.NumField(); i++ {
		field := valueType.Field(i)
		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name == "" {
			name = field.Name
		}
		if name == key {
			return field, true
		}
	}
	return reflect.StructField{}, false
}

func validateMapKey(valueType reflect.Type, key string) error {
	switch valueType {
	case reflect.TypeOf(map[string]map[string]bool{}):
		if !slices.Contains(domain.AllPlatforms, key) {
			return fmt.Errorf("json: unknown field %q", key)
		}
	case reflect.TypeOf(map[string]bool{}):
		if !domain.Kind(key).Valid() {
			return fmt.Errorf("json: unknown field %q", key)
		}
	}
	return nil
}

func mergeJSON(base, patch map[string]any) map[string]any {
	for key, value := range patch {
		if value == nil {
			delete(base, key)
			continue
		}
		patchObject, isPatchObject := value.(map[string]any)
		if !isPatchObject {
			base[key] = value
			continue
		}
		baseObject, isBaseObject := base[key].(map[string]any)
		if !isBaseObject {
			baseObject = map[string]any{}
		}
		base[key] = mergeJSON(baseObject, patchObject)
	}
	return base
}
