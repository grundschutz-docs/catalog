package factbook

import (
	"fmt"
	"io"

	"github.com/grundschutz-docs/catalog/internal/strictjson"
)

type object = map[string]any

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("larger than %d bytes", limit)
	}
	return data, nil
}

// decodeCatalog reads the catalogue with the checks of section 1.1 and
// returns the top-level object.
func decodeCatalog(data []byte) (object, error) {
	v, err := strictjson.DecodeBytes(data)
	if err != nil {
		return nil, err
	}
	o, ok := v.(object)
	if !ok {
		return nil, fmt.Errorf("the top-level value is not an object")
	}
	return o, nil
}

// getString returns the string under key. A value of another type is an error.
func getString(o object, key, where string) (string, bool, error) {
	v, ok := o[key]
	if !ok {
		return "", false, nil
	}
	s, ok := v.(string)
	if !ok {
		return "", false, fmt.Errorf("%s: %+q is not a string", where, clip(key))
	}
	return s, true, nil
}

// getObjects returns the list of objects under key. A value of another type,
// or a list element that is not an object, is an error.
func getObjects(o object, key, where string) ([]object, bool, error) {
	v, ok := o[key]
	if !ok {
		return nil, false, nil
	}
	a, ok := v.([]any)
	if !ok {
		return nil, false, fmt.Errorf("%s: %+q is not a list", where, key)
	}
	out := make([]object, 0, len(a))
	for i, e := range a {
		eo, ok := e.(object)
		if !ok {
			return nil, false, fmt.Errorf("%s: %s[%d] is not an object", where, key, i)
		}
		out = append(out, eo)
	}
	return out, true, nil
}

// prop is one entry of a props list.
type prop struct {
	value      string
	hasValue   bool
	remarks    string
	hasRemarks bool
}

// props is the props list of one element, part or parameter, by name.
type props struct {
	where  string
	byName map[string]prop
}

// readProps reads the props of o. A name that occurs more than once is an
// error (section 1.3).
func readProps(o object, where string) (props, error) {
	ps := props{where: where, byName: map[string]prop{}}
	list, _, err := getObjects(o, "props", where)
	if err != nil {
		return ps, err
	}
	for i, p := range list {
		at := fmt.Sprintf("%s, props[%d]", where, i)
		n, ok, err := getString(p, "name", at)
		if err != nil {
			return ps, err
		}
		if !ok {
			return ps, fmt.Errorf("%s: prop without name", at)
		}
		if _, dup := ps.byName[n]; dup {
			return ps, fmt.Errorf("%s: the prop %+q occurs more than once", where, clip(n))
		}
		var pr prop
		if pr.value, pr.hasValue, err = getString(p, "value", at); err != nil {
			return ps, err
		}
		if pr.remarks, pr.hasRemarks, err = getString(p, "remarks", at); err != nil {
			return ps, err
		}
		ps.byName[n] = pr
	}
	return ps, nil
}

// value returns the value of the prop name. A prop without value is an error.
func (ps props) value(name string) (string, bool, error) {
	p, ok := ps.byName[name]
	if !ok {
		return "", false, nil
	}
	if !p.hasValue {
		return "", false, fmt.Errorf("%s: the prop %+q has no value", ps.where, clip(name))
	}
	return p.value, true, nil
}
