package strict

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
)

type renamed struct {
	reflect.Type
	name string
}

func (r renamed) String() string { return r.name }

// Named keeps a JSON decoding error naming Go types as it always has: names maps each new name to the known one, and
// is asked for the whole type and, when a field of a struct is at fault, for that struct without its package.
func Named(err error, names *strings.Replacer) error {
	var bad *json.UnmarshalTypeError
	if errors.As(err, &bad) {
		bad.Type = renamed{bad.Type, names.Replace(bad.Type.String())}
		bad.Struct = names.Replace(bad.Struct)
	}
	return err
}
