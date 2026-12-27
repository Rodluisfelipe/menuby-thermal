package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func server(t *testing.T, version string, program, served []byte, signer ed25519.PrivateKey) *Source {
	pub, priv, _ := ed25519.GenerateKey(nil)
	if signer == nil {
		signer = priv
	}
	m := []byte(fmt.Sprintf(`{"version":%q,"sha256":"%x"}`, version, sha256.Sum256(program)))
	mux := http.NewServeMux()
	mux.HandleFunc("/latest/download/update.json", func(w http.ResponseWriter, _ *http.Request) { w.Write(m) })
	mux.HandleFunc("/latest/download/update.json.sig", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, base64.StdEncoding.EncodeToString(ed25519.Sign(signer, m)))
	})
	mux.HandleFunc("/download/v"+version+"/"+Asset, func(w http.ResponseWriter, _ *http.Request) { w.Write(served) })
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return &Source{s.URL, pub, s.Client()}
}

func TestUpdate(t *testing.T) {
	good := []byte("new program")
	s := server(t, "1.10.0", good, good, nil)
	m, err := s.Check("1.9.9")
	if err != nil || m == nil {
		t.Fatal(m, err)
	}
	if b, err := s.Download(m); err != nil || string(b) != string(good) {
		t.Fatal(err)
	}
	for _, v := range []string{"1.10.0", "2.0.0"} {
		if m, err := s.Check(v); m != nil || err != nil {
			t.Errorf("%s must stay: %v %v", v, m, err)
		}
	}
}

func TestRejectsOtherSigner(t *testing.T) {
	_, attacker, _ := ed25519.GenerateKey(nil)
	s := server(t, "9.0.0", []byte("x"), []byte("x"), attacker)
	if m, err := s.Check("1.0.0"); err == nil || m != nil {
		t.Fatal("accepted a manifest signed by someone else")
	}
}

func TestRejectsTamperedProgram(t *testing.T) {
	s := server(t, "9.0.0", []byte("good"), []byte("evil"), nil)
	m, err := s.Check("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Download(m); err == nil {
		t.Fatal("accepted a changed program")
	}
}

func TestVersions(t *testing.T) {
	for _, v := range []string{"", "1.2", "1.2.x", "../1.2.3", "-1.0.0"} {
		if _, err := Newer(v, "1.0.0"); err == nil {
			t.Errorf("%q must be invalid", v)
		}
	}
}
