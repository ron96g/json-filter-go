// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonfilter

import (
	"sort"

	"github.com/ron96g/json-filter-go/internal/value"
)

// fromGo converts Go values (maps, slices, numbers, ...) into the value model. Map keys are sorted.
func fromGo(v any) (any, error) {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		obj := value.NewObject()
		for _, k := range keys {
			e, err := fromGo(x[k])
			if err != nil {
				return nil, err
			}
			obj.Set(k, e)
		}
		return obj, nil
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			c, err := fromGo(e)
			if err != nil {
				return nil, err
			}
			out[i] = c
		}
		return out, nil
	case *value.Object, []byte:
		return x, nil
	}
	return normalize(v)
}
