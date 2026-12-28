package needs

import (
	"path"
	"strings"
)

// ConsumerCheck identifies a consumer report in a check, including a shell wrapper
// that turns any non-zero status into 1. Without a typed comparison, the record
// cannot say whether the report found a defect or could not read the delivery.
// A mention in a message or comment is not a call.
func ConsumerCheck(script string) bool {
	for _, cmd := range commands(script) {
		name, args := called(cmd)
		name = path.Base(name)
		for _, nested := range inner(name, args) {
			if ConsumerCheck(nested) {
				return true
			}
		}
		if name != "statusgen" && name != "go" && !strings.HasPrefix(name, "$") {
			continue
		}
		for _, a := range args {
			flag, _, _ := strings.Cut(a.text, "=")
			if flag == "--consumers" || flag == "-consumers" || a.text == "consumers" && name != "go" {
				return true
			}
		}
	}
	return false
}
