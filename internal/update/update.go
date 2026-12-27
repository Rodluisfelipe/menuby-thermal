// Package update downloads new versions. A release is accepted only if its
// manifest carries a valid Ed25519 signature, so a tampered download, mirror or
// even a hijacked release page cannot install anything.
package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

//go:embed update.pub
var publicKey string

// Manifest is update.json, published with every release.
type Manifest struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// Asset is the program's file name in a release.
const Asset = "menuby-thermal.exe"

const maxProgram = 50 << 20

// ErrOff means this build has no update source (for example, a local build).
var ErrOff = errors.New("this build does not update itself")

// Source is where releases live.
type Source struct {
	Base string // https://github.com/owner/repo/releases
	Key  ed25519.PublicKey
	HTTP *http.Client
}

// Official returns the source for a GitHub "owner/repo".
func Official(repo string) (*Source, error) {
	k, err := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKey))
	if repo == "" || err != nil || len(k) != ed25519.PublicKeySize {
		return nil, ErrOff
	}
	return &Source{"https://github.com/" + repo + "/releases", k, &http.Client{Timeout: 5 * time.Minute}}, nil
}

func (s *Source) get(path string, limit int64) ([]byte, error) {
	res, err := s.HTTP.Get(s.Base + path)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", path, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = fmt.Errorf("%s: file too large", path)
	}
	return b, err
}

// Check returns the newer version, or nil if current is up to date.
func (s *Source) Check(current string) (*Manifest, error) {
	raw, err := s.get("/latest/download/update.json", 1<<16)
	if err != nil {
		return nil, err
	}
	sig, err := s.get("/latest/download/update.json.sig", 1<<10)
	if err != nil {
		return nil, err
	}
	sig, err = base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || !ed25519.Verify(s.Key, raw, sig) {
		return nil, errors.New("the update is not signed by Menuby: ignored")
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	newer, err := Newer(m.Version, current)
	if err != nil || !newer { // an old signed release can never replace a new one
		return nil, err
	}
	return &m, nil
}

// Download returns the program, already checked against the signed manifest.
func (s *Source) Download(m *Manifest) ([]byte, error) {
	b, err := s.get("/download/v"+m.Version+"/"+Asset, maxProgram)
	if err != nil {
		return nil, err
	}
	if h := sha256.Sum256(b); !strings.EqualFold(hex.EncodeToString(h[:]), m.SHA256) {
		return nil, errors.New("the download does not match the signed manifest: ignored")
	}
	return b, nil
}

func parse(v string) ([3]int, error) {
	var out [3]int
	p := strings.Split(v, ".")
	if len(p) != 3 {
		return out, fmt.Errorf("invalid version %q", v)
	}
	for i := range p {
		n, err := strconv.ParseUint(p[i], 10, 16)
		if err != nil {
			return out, fmt.Errorf("invalid version %q", v)
		}
		out[i] = int(n)
	}
	return out, nil
}

// Newer reports whether version a is newer than b (both "1.2.3").
func Newer(a, b string) (bool, error) {
	x, err := parse(a)
	if err != nil {
		return false, err
	}
	y, err := parse(b)
	if err != nil {
		return false, err
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i], nil
		}
	}
	return false, nil
}
