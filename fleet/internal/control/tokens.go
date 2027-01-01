package control

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// Token is the attempt's bearer token. It is derived, not stored, so a restarted controller can start the same pod again.
func (c *Controller) Token(attempt int64) string { return c.derive("", "attempt", attempt) }

// ModelToken lets its holder make the attempt's model calls and nothing else, so an outside agent can be given it.
func (c *Controller) ModelToken(attempt int64) string { return c.derive("m", "model", attempt) }

func (c *Controller) derive(prefix, use string, attempt int64) string {
	mac := hmac.New(sha256.New, c.Cfg.AttemptSecret)
	_, _ = fmt.Fprintf(mac, "%s:%d", use, attempt)
	return prefix + strconv.FormatInt(attempt, 10) + "." + hex.EncodeToString(mac.Sum(nil))
}

// AttemptOf checks a token and returns its attempt, without saying whether that attempt is still live.
func (c *Controller) AttemptOf(token string) (int64, bool) { return opens(token, c.Token) }

// ModelAttemptOf does the same for a model token.
func (c *Controller) ModelAttemptOf(token string) (int64, bool) { return opens(token, c.ModelToken) }

// opens takes a token only whole, as it was given out: the number in it says no more than which one to compare it with.
func opens(token string, given func(int64) string) (int64, bool) {
	id, _, _ := strings.Cut(strings.TrimPrefix(token, "m"), ".")
	n, _ := strconv.ParseInt(id, 10, 64)
	if !hmac.Equal([]byte(token), []byte(given(n))) {
		return 0, false
	}
	return n, true
}
