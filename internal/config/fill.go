package config

import (
	"fmt"
	"reflect"
	"strings"
)

// Fill writes the lines of a section in the fields of the same name. A field without a line
// keeps its value, so that several sections can complete each other.
func Fill(s Section, to any) error {
	left := len(s.Keys)
	err := eachField(to, func(k, unit string, f reflect.Value) error {
		text, ok := s.Of[k]
		if !ok {
			return nil
		}
		left--
		return set(f, text, unit)
	})
	if err == nil && left > 0 {
		err = fmt.Errorf("unknown name among %s", strings.Join(s.Keys, ", "))
	}
	if err != nil {
		return fmt.Errorf("[%s] %w", s.Name, err)
	}
	return nil
}

// eachField visits the fields a file can give, with their name there.
func eachField(to any, do func(key, unit string, f reflect.Value) error) error {
	v := reflect.ValueOf(to).Elem()
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if f.Tag.Get("ini") == "-" {
			continue
		}
		if err := do(key(f.Name), f.Tag.Get("unit"), v.Field(i)); err != nil {
			return fmt.Errorf("%s: %w", key(f.Name), err)
		}
	}
	return nil
}

// setWords writes a value that is not a number. It says whether the field was of that kind.
func setWords(f reflect.Value, text string) (bool, error) {
	switch p := f.Addr().Interface().(type) {
	case *string:
		*p = text
	case *[]string:
		*p = nil
		for _, x := range strings.Split(text, ",") {
			*p = append(*p, strings.TrimSpace(x))
		}
	case *bool:
		if *p = text == "yes"; !*p && text != "no" {
			return true, fmt.Errorf("%q should be yes or no", text)
		}
	default:
		return false, nil
	}
	return true, nil
}
