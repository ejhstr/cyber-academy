package docker

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// Docker before version 25 (Debian 12 has 20.10) answers "Pool overlaps" when a network with that name
// is already there, unless it is asked to check for duplicates. Labs and the attacker box create their
// networks at every start, so with such an answer nothing started after the first time.
func TestNetworkCreateTwiceOnOldDocker(t *testing.T) {
	networks := map[string]map[string]any{}
	mux := http.NewServeMux()
	fail := func(w http.ResponseWriter, status int, msg string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": msg})
	}
	mux.HandleFunc("POST /networks/create", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(w, 400, err.Error())
			return
		}
		name, _ := in["Name"].(string)
		if _, ok := networks[name]; ok {
			if in["CheckDuplicate"] == true {
				fail(w, 409, "network with name "+name+" already exists")
			} else {
				fail(w, 403, "Pool overlaps with other one on this address space")
			}
			return
		}
		networks[name] = in
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"Id":"1"}`))
	})
	mux.HandleFunc("GET /networks/{name}", func(w http.ResponseWriter, r *http.Request) {
		n, ok := networks[r.PathValue("name")]
		if !ok {
			fail(w, 404, "no such network")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Id": "1", "Internal": n["Internal"], "Options": n["Options"]})
	})
	sock := filepath.Join(t.TempDir(), "d.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(l) }()
	defer srv.Close()

	c := New(sock)
	spec := NetworkSpec{Name: "academy-home", Subnet: "10.66.0.0/24", Internal: true}
	for _, when := range []string{"first", "second"} {
		if err := c.NetworkCreate(context.Background(), spec); err != nil {
			t.Fatalf("%s start: %v", when, err)
		}
	}
	if o, _ := networks["academy-home"]["Options"].(map[string]any); !strings.EqualFold(o["com.docker.network.bridge.inhibit_ipv4"].(string), "true") {
		t.Error("the network was made without its isolation")
	}
}
