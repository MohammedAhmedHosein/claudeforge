// Package ojson reads and writes JSON while keeping the order of object keys, so a merged
// settings file differs from the original only where something was added or removed.
package ojson

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Value is nil, bool, json.Number, string, []Value or *Object.
type Value = any

// Object is a JSON object that remembers key order.
type Object struct {
	keys   []string
	values map[string]Value
}

// NewObject returns an empty object.
func NewObject() *Object { return &Object{values: map[string]Value{}} }

// Keys in document order.
func (o *Object) Keys() []string { return append([]string(nil), o.keys...) }

// Get returns a value and whether the key exists.
func (o *Object) Get(key string) (Value, bool) { v, ok := o.values[key]; return v, ok }

// Set replaces a value in place or appends a new key at the end.
func (o *Object) Set(key string, v Value) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = v
}

// Delete removes a key.
func (o *Object) Delete(key string) {
	if _, ok := o.values[key]; !ok {
		return
	}
	delete(o.values, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
}

// Len is the number of keys.
func (o *Object) Len() int { return len(o.keys) }

// Parse reads one JSON document.
func Parse(data []byte) (Value, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := parseValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("ojson: unexpected data after the document")
	}
	return v, nil
}

func parseValue(dec *json.Decoder) (Value, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := NewObject()
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key := keyTok.(string)
				v, err := parseValue(dec)
				if err != nil {
					return nil, err
				}
				if _, dup := obj.values[key]; dup {
					return nil, fmt.Errorf("ojson: duplicate key %q", key)
				}
				obj.Set(key, v)
			}
			_, err := dec.Token()
			return obj, err
		case '[':
			list := []Value{}
			for dec.More() {
				v, err := parseValue(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, err := dec.Token()
			return list, err
		}
		return nil, fmt.Errorf("ojson: unexpected %v", t)
	default:
		return tok, nil
	}
}

// Marshal writes v with two-space indentation and a final newline, the format Claude Code uses.
func Marshal(v Value) ([]byte, error) {
	var b bytes.Buffer
	if err := write(&b, v, 0); err != nil {
		return nil, err
	}
	b.WriteByte('\n')
	return b.Bytes(), nil
}

func write(b *bytes.Buffer, v Value, depth int) error {
	indent := strings.Repeat("  ", depth+1)
	switch t := v.(type) {
	case *Object:
		if t.Len() == 0 {
			b.WriteString("{}")
			return nil
		}
		b.WriteString("{\n")
		for i, key := range t.keys {
			b.WriteString(indent)
			writeString(b, key)
			b.WriteString(": ")
			if err := write(b, t.values[key], depth+1); err != nil {
				return err
			}
			if i < len(t.keys)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(strings.Repeat("  ", depth) + "}")
	case []Value:
		if len(t) == 0 {
			b.WriteString("[]")
			return nil
		}
		b.WriteString("[\n")
		for i, item := range t {
			b.WriteString(indent)
			if err := write(b, item, depth+1); err != nil {
				return err
			}
			if i < len(t)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(strings.Repeat("  ", depth) + "]")
	case string:
		writeString(b, t)
	case json.Number:
		b.WriteString(t.String())
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case nil:
		b.WriteString("null")
	case int:
		fmt.Fprintf(b, "%d", t)
	case float64:
		data, _ := json.Marshal(t)
		b.Write(data)
	default:
		return fmt.Errorf("ojson: cannot write %T", v)
	}
	return nil
}

func writeString(b *bytes.Buffer, s string) {
	var tmp bytes.Buffer
	enc := json.NewEncoder(&tmp)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	b.Write(bytes.TrimRight(tmp.Bytes(), "\n"))
}

// Equal compares two values structurally (key order ignored).
func Equal(a, b Value) bool {
	x, _ := Marshal(normalize(a))
	y, _ := Marshal(normalize(b))
	return bytes.Equal(x, y)
}

func normalize(v Value) Value {
	switch t := v.(type) {
	case *Object:
		out := NewObject()
		keys := t.Keys()
		sortStrings(keys)
		for _, k := range keys {
			out.Set(k, normalize(t.values[k]))
		}
		return out
	case []Value:
		out := make([]Value, len(t))
		for i, item := range t {
			out[i] = normalize(item)
		}
		return out
	}
	return v
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
