package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/craiga/devpal/src/crypt"
)

const tokenKey = "enc_token"

func keyPath(dir string) string { return filepath.Join(resolveDir(dir), "devpal.key") }

// SecretPath names a profile's token in the settings API: "Git.profiles.<id>.token".
func SecretPath(profileID string) string { return "Git.profiles." + profileID + ".token" }

func profileMaps(doc map[string]any) []map[string]any {
	list, _ := group(doc, "Git")["profiles"].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, v := range list {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func group(doc map[string]any, name string) map[string]any {
	g, _ := doc[name].(map[string]any)
	return g
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }

// migrateLegacy converts the old single-account layout
// (Git: {host, username, enc_token}) into one profile named "Default".
// An old Git group without a stored token carries nothing worth keeping.
func migrateLegacy(doc map[string]any) {
	g := group(doc, "Git")
	if g == nil {
		return
	}
	_, hasHost := g["host"]
	_, hasUser := g["username"]
	_, hasTok := g[tokenKey]
	if !hasHost && !hasUser && !hasTok {
		return
	}
	profiles, _ := g["profiles"].([]any)
	if str(g, tokenKey) != "" && len(profiles) == 0 {
		host, user := str(g, "host"), str(g, "username")
		if host == "" {
			host = "github.com"
		}
		if user == "" {
			user = "git"
		}
		profiles = []any{map[string]any{"id": "default", "name": "Default", "host": host, "username": user, tokenKey: str(g, tokenKey)}}
	}
	if profiles == nil {
		profiles = []any{}
	}
	doc["Git"] = map[string]any{"profiles": profiles}
}

// decryptSecrets fills each profile's token from the file. Failure is
// recorded in c.SecretError instead of stopping the app, so a lost key doesn't
// lock the user out of the Settings screen where tokens can be re-entered.
func (c *Config) decryptSecrets(dir string) {
	doc, err := readDoc(dir)
	if err != nil {
		return
	}
	sealed := map[string]string{}
	for _, m := range profileMaps(doc) {
		if v := str(m, tokenKey); v != "" {
			sealed[str(m, "id")] = v
		}
	}
	if len(sealed) == 0 {
		return
	}
	key, kerr := crypt.LoadKey(keyPath(dir), false)
	var failed []string
	for i := range c.Git.Profiles {
		p := &c.Git.Profiles[i]
		enc := sealed[p.ID]
		if enc == "" {
			continue
		}
		err := kerr
		if err == nil {
			p.Token, err = crypt.Open(key, enc)
		}
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s (%v)", p.Name, err))
		}
	}
	if len(failed) > 0 {
		c.SecretError = "Access token could not be decrypted for: " + strings.Join(failed, "; ") + ". Enter it again in Settings."
	}
}

// SecretStatus reports, for each stored profile, whether a token is saved.
func SecretStatus(dir string) (map[string]bool, error) {
	doc, err := readDoc(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, m := range profileMaps(doc) {
		out[SecretPath(str(m, "id"))] = str(m, tokenKey) != ""
	}
	return out, nil
}

// hideSecrets removes ciphertext from the values served to the UI and leaves
// an empty token placeholder on every profile.
func hideSecrets(vals map[string]any) map[string]any {
	g := group(vals, "Git")
	if g == nil {
		return vals
	}
	for _, m := range profileMaps(vals) {
		delete(m, tokenKey)
		m["token"] = ""
	}
	if _, ok := g["profiles"]; !ok {
		g["profiles"] = []any{}
	}
	return vals
}

// captureSecrets remembers the stored ciphertext of every profile by ID.
func captureSecrets(doc map[string]any) map[string]string {
	prev := map[string]string{}
	for _, m := range profileMaps(doc) {
		if v := str(m, tokenKey); v != "" {
			prev[str(m, "id")] = v
		}
	}
	return prev
}

func newID() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// applySecrets runs after updates are merged into doc. It gives new profiles
// an ID and settles each profile's token: a non-empty string is encrypted and
// stored, empty or absent keeps what was stored, null removes it. Plain-text
// and client-supplied ciphertext are always stripped, so only values this
// function encrypts can reach the file.
func applySecrets(dir string, doc map[string]any, prev map[string]string) error {
	used := map[string]bool{}
	for _, m := range profileMaps(doc) {
		if id := str(m, "id"); id != "" {
			used[id] = true
		}
	}
	for _, m := range profileMaps(doc) {
		id := str(m, "id")
		if id == "" {
			for {
				n, err := newID()
				if err != nil {
					return err
				}
				if !used[n] {
					id = n
					break
				}
			}
			used[id] = true
			m["id"] = id
		}
		raw, provided := m["token"]
		delete(m, "token")
		delete(m, tokenKey)

		switch v := raw.(type) {
		case nil:
			if !provided && prev[id] != "" {
				m[tokenKey] = prev[id]
			} // explicit null clears
		case string:
			switch {
			case v == "":
				if prev[id] != "" {
					m[tokenKey] = prev[id]
				}
			case strings.ContainsAny(v, " \t\r\n\x00") || len(v) > 1024:
				return fmt.Errorf("%w: the access token for %q must be a single token without spaces", ErrInvalid, str(m, "name"))
			default:
				key, err := crypt.LoadKey(keyPath(dir), true)
				if err != nil {
					return err
				}
				sealed, err := crypt.Seal(key, v)
				if err != nil {
					return err
				}
				m[tokenKey] = sealed
			}
		default:
			return fmt.Errorf("%w: the access token for %q must be text", ErrInvalid, str(m, "name"))
		}
	}
	return nil
}
