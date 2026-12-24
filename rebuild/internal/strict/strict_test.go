package strict

import "testing"

func TestDecode(t *testing.T) {
	type inner struct {
		N int `json:"n"`
	}
	type doc struct {
		A  string  `json:"a"`
		In []inner `json:"in,omitempty"`
		B  bool    `json:",omitempty"`
	}
	for raw, good := range map[string]bool{
		`{"a":"x","in":[{"n":1}],"B":true}`: true,
		`{"a":"x"} `:                        true,
		`{"a":"x"}{}`:                       false,
		`{"a":"x","a":"y"}`:                 false,
		`{"A":"x"}`:                         false,
		`{"a":"x","zz":1}`:                  false,
		`{"in":[{"n":1,"n":2}]}`:            false,
		`{"in":[{"N":1}]}`:                  false,
		`{"a":3}`:                           false,
		``:                                  false,
	} {
		var d doc
		if err := Decode([]byte(raw), &d); (err == nil) != good {
			t.Errorf("Decode(%s) = %v", raw, err)
		}
	}
}
