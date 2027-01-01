package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// GraphQLAnswer is an error when raw, GitHub's HTTP 200 answer to a GraphQL request, answers nothing:
// it has no data, or null for what was asked. GitHub refuses a request that way too, with only a
// message, for example over its secondary rate limit. Decoded, such an answer looks like one that
// found nothing. An answer that lists errors passes: its reader knows which part of it they are about.
func GraphQLAnswer(raw []byte) error {
	var a struct {
		Data    map[string]json.RawMessage
		Errors  []json.RawMessage
		Message string
	}
	_ = json.Unmarshal(raw, &a) // a part of another type stays empty, and then it is no answer
	if len(a.Errors) > 0 {
		return nil
	}
	delete(a.Data, "_assayPerf") // what the answer cost is not what the caller asked for
	if len(a.Data) == 0 {
		return noGraphQLData("/graphql", "data", a.Message)
	}
	for field, v := range a.Data {
		if string(v) == "null" && field != "node" { // a null node says that there is no such item
			return noGraphQLData("/graphql", field, a.Message)
		}
	}
	return nil
}

// noGraphQLData is the error for an HTTP 200 without what was asked. Its message is a limit when the
// same words with another status are one.
func noGraphQLData(path, missing, message string) *DeskError {
	ae := &ForgeAPIError{Status: http.StatusOK, Method: http.MethodPost, Path: path, Message: message,
		Body:        "the answer has no " + StripControl(missing),
		RateLimited: GhRateLimitSignature.MatchString(fmt.Sprintf("HTTP %d: %s", http.StatusOK, message))}
	if message != "" {
		ae.Body += ": " + StripControl(message)
	}
	return Unverifiable("could-not-check", ae)
}

// answerStart keeps the first bytes of an answer that is read as a stream: one without data is short.
type answerStart []byte

func (s *answerStart) Write(p []byte) (int, error) {
	*s = append(*s, p[:min(len(p), 4096-len(*s))]...)
	return len(p), nil
}
