package fakes

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// Secret is one kind of secret as it can stand in a text, made up for tests.
type Secret struct {
	Name string
	Text string // as it is written
	Core string // the part of Text that nobody may read
}

// Secrets are all kinds that the fleet has to do with. A test of a way out for text goes through all of them.
func Secrets() []Secret {
	word := strings.Repeat("Qz7", 14)
	var all []Secret
	add := func(name, before, core, after string) { all = append(all, Secret{name, before + core + after, core}) }
	for _, p := range []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"} { // with _ in them, as some have
		add(p, "", p+word[:22]+"_"+word, "")
	}
	b64 := base64.RawURLEncoding.EncodeToString
	jwt := b64([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + b64([]byte(`{"iss":"12345","exp":1}`)) + "." + b64([]byte(word))
	add("JWT", "", jwt, "")
	add("App token that holds a JWT", "", "ghs_12345_"+jwt, "")
	key := strings.Repeat("MIIEow"+word+"\n", 6)
	add("App key", "-----BEGIN RSA "+"PRIVATE KEY-----\n", key, "-----END RSA "+"PRIVATE KEY-----")
	add("App key, PKCS 8, escaped", "-----BEGIN "+"PRIVATE KEY-----\\n", strings.ReplaceAll(key, "\n", `\n`), "-----END "+"PRIVATE KEY-----")
	add("model key", "", "sk-ant-api03-"+word[:9]+"_"+word+"-x_"+word, "")
	hex := strings.Repeat("0a1b2c3d", 8)
	add("attempt token", "1766000007.", hex, "")
	add("model token", "m1766000007.", hex, "")
	add("basic auth in a URL", "https://x-access-token:", "p"+word, "@forge.example/o/r.git")
	add("token as user of a URL", "https://", word, "@forge.example/o/r.git")
	add("database address", "postgres://fleet:", "p%40"+word+":@x", "@db.example:5432/fleet")
	add("database address in words", "host=db user=fleet password=", word, " dbname=fleet")
	add("database address in other words", "password=", "'"+word+" x'", " host=db user=fleet")
	add("database password in the environment", "PGPASSWORD=", word, "")
	add("git credential", "Authorization: Basic ", base64.StdEncoding.EncodeToString([]byte("x-access-token:"+word)), "")
	add("git credential alone", "", base64.StdEncoding.EncodeToString([]byte("x-access-token:ghs_"+word)), "")
	add("bearer header", "authorization: Bearer ", word, "")
	add("header in JSON", `"Authorization":"token `, word, `"`)
	add("key header", "x-api-key: ", word, "")
	return all
}

// Left says which part of the secret can still be read in a text, "" if none. Eight letters in a row count.
func (s Secret) Left(text string) string {
	for i := 0; i+8 <= len(s.Core); i++ {
		if part := s.Core[i : i+8]; strings.Contains(text, part) {
			return fmt.Sprintf("%q of %s", part, s.Name)
		}
	}
	return ""
}
