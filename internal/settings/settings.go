// Package settings merges ClaudeForge's entries into Claude Code's settings.json and takes them
// out again, touching nothing else. Every change is described by a Change, which is saved in the
// install manifest so a later uninstall removes exactly what was added.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/MohammedAhmedHosein/claudeforge/internal/fsutil"
	"github.com/MohammedAhmedHosein/claudeforge/internal/ojson"
)

// Desired is what ClaudeForge wants present.
type Desired struct {
	Permissions map[string][]string    // "allow", "ask", "deny" -> rules
	Values      map[string]ojson.Value // top-level keys, for example skillListingBudgetFraction
	// Defaults are top-level keys set only when the user has none, such as statusLine; a value
	// the user already has is never replaced.
	Defaults map[string]ojson.Value
}

// Change records what Apply did.
type Change struct {
	Permissions map[string][]string    `json:"permissions,omitempty"` // only the rules that were not there before
	Values      map[string]ValueChange `json:"values,omitempty"`
}

// ValueChange remembers the old value of a top-level key; Old is null when the key was absent.
type ValueChange struct {
	Old json.RawMessage `json:"old"`
	New json.RawMessage `json:"new"`
}

// ErrNotObject means settings.json is not a JSON object, so nothing is changed.
var ErrNotObject = errors.New("settings.json is not a JSON object")

// Load reads settings.json; a missing file is an empty object.
func Load(path string) (*ojson.Object, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ojson.NewObject(), nil
	}
	if err != nil {
		return nil, err
	}
	v, err := ojson.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s is not valid JSON (%v); nothing was changed", path, err)
	}
	obj, ok := v.(*ojson.Object)
	if !ok {
		return nil, ErrNotObject
	}
	return obj, nil
}

// Save writes the document atomically.
func Save(path string, doc *ojson.Object) error {
	data, err := ojson.Marshal(doc)
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(path, data, 0o644)
}

// Apply first reverts prev (the last install's change, may be nil), then adds what is desired.
func Apply(doc *ojson.Object, want Desired, prev *Change) (*Change, error) {
	if err := Revert(doc, prev); err != nil {
		return nil, err
	}
	change := &Change{Permissions: map[string][]string{}, Values: map[string]ValueChange{}}
	if len(want.Permissions) > 0 {
		perms, err := object(doc, "permissions")
		if err != nil {
			return nil, err
		}
		for _, kind := range []string{"allow", "ask", "deny"} {
			rules := want.Permissions[kind]
			if len(rules) == 0 {
				continue
			}
			list, err := strings(perms, kind)
			if err != nil {
				return nil, err
			}
			have := map[string]bool{}
			for _, r := range list {
				have[r] = true
			}
			for _, rule := range rules {
				if !have[rule] {
					list = append(list, rule)
					change.Permissions[kind] = append(change.Permissions[kind], rule)
					have[rule] = true
				}
			}
			perms.Set(kind, toValues(list))
		}
	}
	for _, key := range sortedKeys(want.Values) { // sorted, so a reinstall writes the same file
		value := want.Values[key]
		old := json.RawMessage("null")
		if v, ok := doc.Get(key); ok {
			data, err := ojson.Marshal(v)
			if err != nil {
				return nil, err
			}
			old = trim(data)
		}
		data, err := ojson.Marshal(value)
		if err != nil {
			return nil, err
		}
		change.Values[key] = ValueChange{Old: old, New: trim(data)}
		doc.Set(key, value)
	}
	for _, key := range sortedKeys(want.Defaults) {
		value := want.Defaults[key]
		data, err := ojson.Marshal(value)
		if err != nil {
			return nil, err
		}
		if current, taken := doc.Get(key); taken {
			// A value identical to ClaudeForge's own is ClaudeForge's (left by a rollback to a
			// version that could not track it), so it is claimed again; anything else is the user's.
			have, _ := ojson.Marshal(current)
			if string(trim(have)) == string(trim(data)) {
				change.Values[key] = ValueChange{Old: json.RawMessage("null"), New: trim(data)}
			}
			continue
		}
		change.Values[key] = ValueChange{Old: json.RawMessage("null"), New: trim(data)}
		doc.Set(key, value)
	}
	return change, nil
}

// Revert removes the rules a Change added and restores the values it replaced, unless the user
// changed them since; a value the user edited after install is left alone.
func Revert(doc *ojson.Object, change *Change) error {
	if change == nil {
		return nil
	}
	if v, ok := doc.Get("permissions"); ok {
		perms, isObj := v.(*ojson.Object)
		if !isObj {
			return fmt.Errorf("permissions in settings.json is not an object")
		}
		for kind, added := range change.Permissions {
			list, err := strings(perms, kind)
			if err != nil {
				return err
			}
			drop := map[string]bool{}
			for _, r := range added {
				drop[r] = true
			}
			kept := list[:0]
			for _, r := range list {
				if !drop[r] {
					kept = append(kept, r)
				}
			}
			if len(kept) == 0 {
				perms.Delete(kind)
			} else {
				perms.Set(kind, toValues(kept))
			}
		}
		if perms.Len() == 0 {
			doc.Delete("permissions")
		}
	}
	for key, vc := range change.Values {
		current, ok := doc.Get(key)
		if !ok {
			continue
		}
		data, _ := ojson.Marshal(current)
		// both sides normalised: the manifest stores vc.New re-indented by json.MarshalIndent
		if string(trim(data)) != string(trim(vc.New)) {
			continue // the user changed it after install
		}
		if string(vc.Old) == "null" {
			doc.Delete(key)
			continue
		}
		old, err := ojson.Parse(vc.Old)
		if err != nil {
			return err
		}
		doc.Set(key, old)
	}
	return nil
}

func object(doc *ojson.Object, key string) (*ojson.Object, error) {
	v, ok := doc.Get(key)
	if !ok {
		obj := ojson.NewObject()
		doc.Set(key, obj)
		return obj, nil
	}
	obj, isObj := v.(*ojson.Object)
	if !isObj {
		return nil, fmt.Errorf("%s in settings.json is not an object; nothing was changed", key)
	}
	return obj, nil
}

func strings(obj *ojson.Object, key string) ([]string, error) {
	v, ok := obj.Get(key)
	if !ok {
		return nil, nil
	}
	list, isList := v.([]ojson.Value)
	if !isList {
		return nil, fmt.Errorf("permissions.%s in settings.json is not a list", key)
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, isString := item.(string)
		if !isString {
			return nil, fmt.Errorf("permissions.%s has a non-string entry", key)
		}
		out = append(out, s)
	}
	return out, nil
}

func toValues(list []string) []ojson.Value {
	out := make([]ojson.Value, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

func trim(data []byte) json.RawMessage {
	for len(data) > 0 && (data[len(data)-1] == '\n' || data[len(data)-1] == ' ') {
		data = data[:len(data)-1]
	}
	v, err := ojson.Parse(data)
	if err != nil {
		return json.RawMessage(data)
	}
	compact, _ := json.Marshal(plain(v))
	return compact
}

// plain converts to encoding/json types with sorted keys, so stored values compare reliably.
func plain(v ojson.Value) any {
	switch t := v.(type) {
	case *ojson.Object:
		out := map[string]any{}
		for _, k := range t.Keys() {
			x, _ := t.Get(k)
			out[k] = plain(x)
		}
		return out
	case []ojson.Value:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = plain(x)
		}
		return out
	}
	return v
}

func sortedKeys(m map[string]ojson.Value) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
