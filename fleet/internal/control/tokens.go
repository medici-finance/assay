package control

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// ModelToken lets its holder make the attempt's model calls and nothing else, so an outside agent can be given it.
func (c *Controller) ModelToken(attempt int64) string {
	mac := hmac.New(sha256.New, c.Cfg.AttemptSecret)
	_, _ = fmt.Fprintf(mac, "model:%d", attempt)
	return "m" + strconv.FormatInt(attempt, 10) + "." + hex.EncodeToString(mac.Sum(nil))
}

// ModelAttemptOf checks a model token and returns its attempt, without saying whether that attempt is still live.
func (c *Controller) ModelAttemptOf(token string) (int64, bool) {
	id, _, _ := strings.Cut(strings.TrimPrefix(token, "m"), ".")
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, hmac.Equal([]byte(token), []byte(c.ModelToken(n)))
}
