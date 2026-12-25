package admin_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	sfuID      = "0199a000-0000-7000-8000-00000000a021"
	otherSFUID = "0199a000-0000-7000-8000-00000000a022"
	turnID     = "0199a000-0000-7000-8000-00000000a023"
	embeddedID = "0199a000-0000-7000-8000-00000000a024"

	nodeKey    = "bpn_s3cret"
	controlURL = "https://api.example.com"
)

// callNode is a node of the instance, with more over what it has.
func callNode(id, name, kind string, more object) object {
	n := object{
		"id": id, "name": name, "kind": kind, "capacity": 100, "region": nil, "url": nil, "turn_urls": nil,
		"embedded": false, "state": "active", "state_changed_at": "2026-12-01T10:00:00Z", "health": "up",
		"accepts_calls": nil, "in_use": false, "calls": nil, "devices": nil, "relays": nil, "load_at": nil,
		"bandwidth_out": nil, "cpu": nil, "version": "v1.12.0", "last_seen_at": "2026-12-02T10:00:00Z",
		"down_since": nil, "public_ips": nil, "key_pending": false, "key_conflict_at": nil, "from_init": false,
	}
	if kind == "sfu" {
		maps.Copy(n, object{"url": "wss://" + name + ".example.com/", "accepts_calls": true, "calls": 0, "devices": 0})
	} else {
		maps.Copy(n, object{"turn_urls": []string{"turn:" + name + ".example.com:3478"}, "relays": 0})
	}
	maps.Copy(n, more)
	return n
}

// withNodes is instance with nodes for its calls.
func withNodes(t *testing.T, nodes ...object) *testhelpers.SignedIn {
	t.Helper()
	f := instance(t)
	f.Answer("GET /calls/nodes", 200, func(r *http.Request) any {
		list := []object{}
		for _, n := range nodes {
			if kind := r.URL.Query().Get("kind"); kind == "" || kind == n["kind"] {
				list = append(list, n)
			}
		}
		return object{"list": list}
	})
	return f
}

// nodes runs bp admin nodes, which must end with code, and returns its
// stdout and its messages.
func nodes(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) (string, string) {
	t.Helper()
	got, stdout, stderr := f.Run(t, append([]string{"adm", "nodes"}, args...)...)
	require.Equal(t, code, got, "%v: %s", args, stderr)
	return stdout, stderr
}

func turnKeys(rotatable bool) object {
	return object{"list": []object{
		{
			"kind": "room", "rotatable": true, "id": "r8", "created_at": "2026-12-01T10:00:00Z",
			"next_rotation_at": "2027-03-01T10:00:00Z", "rotating": true, "previous_valid_until": nil,
			"waiting_nodes": []object{{"id": sfuID, "name": "calls-1"}},
		},
		{"kind": "turn", "rotatable": rotatable},
	}}
}

func TestNodes(t *testing.T) {
	t.Parallel()
	f := withNodes(t,
		callNode(sfuID, "calls-1", "sfu", object{
			"calls": 2, "devices": 7, "in_use": true, "bandwidth_out": 12_340_000, "cpu": 31.6, "region": "Paris",
			"key_conflict_at": "2026-12-02T10:00:00Z", "from_init": true, "key_pending": true,
			"public_ips": []string{"192.0.2.1"},
		}),
		callNode(turnID, "turn-1", "turn", object{"state": "draining", "health": "registered", "relays": nil}),
	)
	stdout, said := nodes(t, f, exitcode.OK, "ls", "--type", "sfu", "cal", "ls")
	assert.Contains(t, stdout, "calls-1\tsfu\tactive\tconnected, key used twice\t7/100\t2\tv1.12.0\t2026-12-02 ")
	assert.NotContains(t, stdout, "turn-1")
	assert.Empty(t, said)
	calls := f.Calls()
	assert.Equal(t, "name=cal%20ls&kind=sfu&order=name", calls[len(calls)-1].Query)
	stdout, _ = nodes(t, f, exitcode.OK, "ls")
	assert.Contains(t, stdout, "turn-1\tturn\tdraining\tnever connected\t?/100\t\t")
	nodes(t, f, exitcode.Usage, "ls", "--type", "coturn")

	stdout, _ = nodes(t, f, exitcode.OK, "show", "calls-1")
	for _, want := range []string{
		sfuID, "Region: Paris", "wss://calls-1.example.com/", "Gets new calls: yes", "In use: yes", "Devices: 7/100",
		"12.3 Mbit/s", "Processor: 32%", "192.0.2.1", "two servers use its key", "INIT_CALLS_NODES",
		"the previous one still works",
	} {
		assert.Contains(t, stdout, want)
	}
	stdout, _ = nodes(t, f, exitcode.OK, "show", turnID)
	assert.Contains(t, stdout, "Address: turn:turn-1.example.com:3478\n")
	assert.Contains(t, stdout, "Relays: ?/100", "unknown is never 0")
	assert.NotContains(t, stdout, "Gets new calls")
	stdout, _ = nodes(t, f, exitcode.OK, "show", "turn-1", "--json")
	assert.Contains(t, stdout, `"relays": null`)
	nodes(t, f, exitcode.NotFound, "show", "nowhere")
	nodes(t, f, exitcode.Usage, "show")
}

func TestNodesEmbedded(t *testing.T) {
	t.Parallel()
	embedded := callNode(embeddedID, "embedded", "sfu", object{"embedded": true, "cpu": 0})
	idle := callNode(sfuID, "calls-1", "sfu", object{"accepts_calls": false})
	f := withNodes(t, embedded, idle)
	f.Answer("POST /calls/nodes", 201, object{"node": idle, "key": nodeKey, "control_url": controlURL})
	_, said := nodes(t, f, exitcode.OK, "ls")
	assert.Contains(t, said, "SFU_EMBEDDED")
	stdout, _ := nodes(t, f, exitcode.OK, "show", "embedded")
	assert.NotContains(t, stdout, "Processor", "0 is unknown, but on Linux")
	_, said = nodes(t, f, exitcode.OK, "ls", "--quiet")
	assert.Empty(t, said)
	_, said = nodes(t, f, exitcode.OK, "create", "sfu", "calls-1", "--url", "wss://a.example.com/", "--capacity", "9")
	assert.Contains(t, said, "SFU_EMBEDDED")
	before := len(changes(f))
	for _, args := range [][]string{
		{"update", "embedded", "--name", "x"},
		{"drain", "embedded"},
		{"activate", "embedded"},
		{"replace-key", "embedded", "--yes"},
		{"rm", "embedded", "--yes", "--force"},
	} {
		nodes(t, f, exitcode.Conflict, args...)
	}
	assert.Len(t, changes(f), before)

	_, said = nodes(t, withNodes(t, embedded), exitcode.OK, "ls")
	assert.Empty(t, said, "no other SFU waits for calls")
}

func TestNodesServerTooOld(t *testing.T) {
	t.Parallel()
	f := instance(t)
	for _, args := range [][]string{
		{"ls"}, {"show", "calls-1"}, {"keys"}, {"rotate-key", "room"},
		{"create", "turn", "turn-1", "--turn-url", "turn:a.example.com", "--capacity", "9"},
	} {
		_, said := nodes(t, f, exitcode.ServerTooOld, args...)
		assert.Contains(t, said, "too old")
	}
}

func TestNodeCreate(t *testing.T) {
	t.Parallel()
	f := withNodes(t)
	f.Answer("POST /calls/nodes", 201, object{
		"node": callNode(sfuID, "calls-2", "sfu", nil), "key": nodeKey, "control_url": controlURL,
	})
	args := []string{"create", "sfu", "calls-2", "--url", "wss://sfu2.example.com/", "--capacity", "150"}
	stdout, said := nodes(t, f, exitcode.OK, args...)
	const env = "SFU_CONTROL_URL=" + controlURL + "\nSFU_CONTROL_KEY=" + nodeKey + "\n"
	assert.Equal(t, env, stdout)
	assert.Contains(t, said, "node calls-2 registered")
	assert.NotContains(t, said, nodeKey)
	assert.Contains(t, said, "in its Content-Security-Policy")
	stdout, _ = nodes(t, f, exitcode.OK, append(args, "--quiet", "--region", " Paris ", "--draining")...)
	assert.Equal(t, env, stdout, "the key can't be read again")
	stdout, _ = nodes(t, f, exitcode.OK, append(args, "--json")...)
	var made struct {
		Node struct {
			Name string `json:"name"`
		} `json:"node"`
		Key        string `json:"key"`
		ControlURL string `json:"control_url"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &made), "one document alone")
	assert.Equal(t, nodeKey, made.Key)
	assert.Equal(t, "calls-2", made.Node.Name)
	got := sent(f, http.MethodPost)
	assert.JSONEq(t, `{"kind":"sfu","name":"calls-2","url":"wss://sfu2.example.com/","capacity":150}`, got[0])
	assert.JSONEq(t, `{"kind":"sfu","name":"calls-2","url":"wss://sfu2.example.com/","capacity":150,
		"region":"Paris","state":"draining"}`, got[1])

	for _, args := range [][]string{
		{"create"},
		{"create", "sfu"},
		{"create", "coturn", "x"},
		{"create", "sfu", " ", "--url", "wss://a.example.com/", "--capacity", "9"},
		{"create", "sfu", "x", "--url", "wss://a.example.com/"},
		{"create", "sfu", "x", "--capacity", "9"},
		{"create", "sfu", "x", "--capacity", "0", "--url", "wss://a.example.com/"},
		{"create", "sfu", "x", "--capacity", "100001", "--url", "wss://a.example.com/"},
		{"create", "sfu", "x", "--capacity", "9", "--url", "https://a.example.com/"},
		{"create", "sfu", "x", "--capacity", "9", "--turn-url", "turn:a.example.com"},
		{"create", "turn", "x", "--capacity", "9", "--url", "wss://a.example.com/"},
		{"create", "turn", "x", "--capacity", "9", "--turn-url", "stun:a.example.com"},
	} {
		nodes(t, f, exitcode.Usage, args...)
	}
	assert.Len(t, sent(f, http.MethodPost), 3)
}

func TestNodeCreateTURN(t *testing.T) {
	t.Parallel()
	f := withNodes(t)
	f.Answer("POST /calls/nodes", 201, object{
		"node": callNode(turnID, "turn-1", "turn", nil), "key": nodeKey, "control_url": controlURL,
	})
	stdout, _ := nodes(t, f, exitcode.OK, "add", "turn", "turn-1", "--capacity", "200",
		"--turn-url", "turn:turn.example.com:3478?transport=udp", "--turn-url", "turns:turn.example.com:5349")
	assert.Equal(t, "TURN_CONTROL_URL="+controlURL+"\nTURN_CONTROL_KEY="+nodeKey+"\n", stdout)
	assert.JSONEq(t, `{"kind":"turn","name":"turn-1","capacity":200,
		"turn_urls":["turn:turn.example.com:3478?transport=udp","turns:turn.example.com:5349"]}`,
		sent(f, http.MethodPost)[0])
}

func TestNodeRefused(t *testing.T) {
	t.Parallel()
	f := withNodes(t)
	f.Answer("POST /calls/nodes", 409, object{
		"type": "CallNodeNameUsed", "message": "Another call server has this name",
	})
	stdout, said := nodes(t, f, exitcode.Conflict,
		"create", "sfu", "calls-1", "--url", "wss://a.example.com/", "--capacity", "9")
	assert.Contains(t, said, "Another call server has this name")
	assert.Empty(t, stdout)
}

func TestNodeUpdate(t *testing.T) {
	t.Parallel()
	busy := callNode(sfuID, "calls-1", "sfu", object{"calls": 1, "in_use": true, "region": "Paris"})
	f := withNodes(t, busy, callNode(turnID, "turn-1", "turn", nil))
	f.Answer("PATCH /calls/nodes/"+sfuID, 200, busy)
	f.Answer("PATCH /calls/nodes/"+turnID, 200, callNode(turnID, "turn-1", "turn", nil))
	nodes(t, f, exitcode.OK, "update", "calls-1", "--name", "calls-9", "--capacity", "50", "--region", "")
	_, said := nodes(t, f, exitcode.OK, "edit", "calls-1", "--url", "wss://new.example.com/")
	assert.Contains(t, said, "keep the previous address, wss://calls-1.example.com/")
	assert.Contains(t, said, "in its Content-Security-Policy")
	nodes(t, f, exitcode.OK, "update", "turn-1", "--turn-url", "turn:b.example.com")
	_, said = nodes(t, f, exitcode.OK, "update", "calls-1", "--capacity", "100", "--region", "Paris")
	assert.Contains(t, said, "nothing changed")
	var bodies []object
	for _, c := range f.Calls() {
		if c.Method == http.MethodPatch {
			bodies = append(bodies, c.Body)
		}
	}
	assert.Equal(t, []object{
		{"name": "calls-9", "capacity": 50.0, "region": ""},
		{"url": "wss://new.example.com/"},
		{"turn_urls": []any{"turn:b.example.com"}},
	}, bodies)
	for _, args := range [][]string{
		{"calls-1"},
		{"calls-1", "--name", ""},
		{"calls-1", "--url", ""},
		{"calls-1", "--turn-url", "turn:b.example.com"},
		{"turn-1", "--url", "wss://b.example.com/"},
		{"--capacity", "9"},
	} {
		nodes(t, f, exitcode.Usage, append([]string{"update"}, args...)...)
	}
}

func TestNodeDrain(t *testing.T) {
	t.Parallel()
	busy := object{"state": "draining", "accepts_calls": false, "in_use": true, "calls": 1, "devices": 3}
	f := withNodes(t, callNode(sfuID, "calls-1", "sfu", nil), callNode(otherSFUID, "calls-2", "sfu", nil))
	f.Answer("PATCH /calls/nodes/"+sfuID, 200, callNode(sfuID, "calls-1", "sfu", busy))
	var reads atomic.Int32
	f.Answer("GET /calls/nodes/"+sfuID, 200, func(*http.Request) any {
		if reads.Add(1) < 2 {
			return callNode(sfuID, "calls-1", "sfu", busy)
		}
		return callNode(sfuID, "calls-1", "sfu", object{"state": "draining"})
	})
	_, said := nodes(t, f, exitcode.OK, "drain", "calls-1")
	assert.Contains(t, said, "Don't stop its server yet: 1 call, 3 devices")
	assert.NotContains(t, said, "No other SFU")
	assert.Zero(t, reads.Load())
	assert.Equal(
		t,
		[]string{`{"capacity":null,"name":null,"region":null,"state":"draining","turn_urls":null,"url":null}`},
		sent(f, http.MethodPatch),
	)

	_, said = nodes(t, f, exitcode.OK, "drain", "calls-1", "--wait", "--max-wait", "1m")
	assert.Contains(t, said, "Waiting for calls-1: 1 call, 3 devices")
	assert.Contains(t, said, "nothing uses calls-1: stop its server")
	assert.Equal(t, int32(2), reads.Load())
	reads.Store(0)
	stdout, said := nodes(t, f, exitcode.OK, "drain", "calls-1", "--wait", "--json")
	assert.Contains(t, stdout, `"in_use": false`)
	assert.Empty(t, said)

	nodes(t, f, exitcode.Usage, "drain", "calls-1", "--max-wait", "1m")
	nodes(t, f, exitcode.Usage, "drain", "calls-1", "--wait", "--max-wait", "soon")
	nodes(t, f, exitcode.Usage, "drain", "calls-1", "--wait", "--max-wait", "0s")
}

func TestNodeDrainStopped(t *testing.T) {
	t.Parallel()
	draining := object{"state": "draining", "in_use": true}
	for name, tt := range map[string]struct {
		status int
		read   any
		args   []string
		code   int
		want   string
	}{
		"too long": {
			200, callNode(turnID, "turn-1", "turn", draining), []string{"--max-wait", "300ms"}, exitcode.Conflict,
			"turn-1 is still in use after 300ms: devices may still be opening a relay",
		},
		"back in service": {
			200, callNode(turnID, "turn-1", "turn", nil), nil, exitcode.Conflict, "put back in service",
		},
		"deleted":    {404, object{"type": "NotFound"}, nil, exitcode.NotFound, "NotFound"},
		"signed out": {401, object{"type": "Unauthorized"}, nil, exitcode.Unauthenticated, "bp auth instance"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := withNodes(t, callNode(turnID, "turn-1", "turn", nil))
			f.Answer("PATCH /calls/nodes/"+turnID, 200, callNode(turnID, "turn-1", "turn", draining))
			f.Answer("GET /calls/nodes/"+turnID, tt.status, tt.read)
			stdout, said := nodes(t, f, tt.code, append([]string{"drain", "turn-1", "--wait"}, tt.args...)...)
			assert.Contains(t, said, tt.want)
			assert.Empty(t, stdout)
		})
	}
}

func TestNodeDrainOutage(t *testing.T) {
	t.Parallel()
	f := withNodes(t, callNode(turnID, "turn-1", "turn", nil))
	f.Answer("PATCH /calls/nodes/"+turnID, 200,
		callNode(turnID, "turn-1", "turn", object{"state": "draining", "in_use": true, "relays": 2}))
	var reads atomic.Int32
	f.Instance.Handle("GET /calls/nodes/"+turnID, func(w http.ResponseWriter, _ *http.Request) {
		if reads.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(callNode(turnID, "turn-1", "turn", object{"state": "draining"}))
	})
	_, said := nodes(t, f, exitcode.OK, "drain", "turn-1", "--wait")
	assert.Contains(t, said, "2 relays")
	assert.Contains(t, said, "nothing uses turn-1")
}

func TestNodeDrainLast(t *testing.T) {
	t.Parallel()
	f := withNodes(t,
		callNode(sfuID, "calls-1", "sfu", nil),
		callNode(otherSFUID, "calls-2", "sfu", object{"accepts_calls": false, "health": "down"}),
	)
	f.Answer("PATCH /calls/nodes/"+sfuID, 200, callNode(sfuID, "calls-1", "sfu", object{"state": "draining"}))
	_, said := nodes(t, f, exitcode.OK, "drain", "calls-1")
	assert.Contains(t, said, "No other SFU gets new calls")
	assert.Contains(t, said, "nothing uses calls-1")
}

func TestNodeActivate(t *testing.T) {
	t.Parallel()
	f := withNodes(t, callNode(sfuID, "calls-1", "sfu", object{"state": "draining", "accepts_calls": false}))
	f.Answer("PATCH /calls/nodes/"+sfuID, 200, callNode(sfuID, "calls-1", "sfu", nil))
	_, said := nodes(t, f, exitcode.OK, "activate", "calls-1")
	assert.Contains(t, said, "calls-1 is in service")
	assert.Contains(t, sent(f, http.MethodPatch)[0], `"state":"active"`)
	nodes(t, f, exitcode.Usage, "activate")
}

func TestNodeReplaceKey(t *testing.T) {
	t.Parallel()
	turn := callNode(turnID, "turn-1", "turn", nil)
	f := withNodes(t, turn)
	f.Answer("POST /calls/nodes/"+turnID+"/key", 200, object{"node": turn, "key": nodeKey, "control_url": controlURL})
	nodes(t, f, exitcode.Usage, "replace-key", "turn-1")
	assert.Empty(t, changes(f), "it asks first")
	stdout, said := nodes(t, f, exitcode.OK, "replace-key", "turn-1", "--yes")
	assert.Contains(t, stdout, "TURN_CONTROL_KEY="+nodeKey+"\n")
	assert.NotContains(t, said, "rotate-key")
	_, said = nodes(t, f, exitcode.OK, "replace-key", "turn-1", "--drop-old", "--yes")
	assert.Contains(t, said, "bp adm nodes rotate-key turn --drop-old")
	assert.Equal(t, []string{`{}`, `{"drop_old":true}`}, sent(f, http.MethodPost))
}

func TestNodeDelete(t *testing.T) {
	t.Parallel()
	f := withNodes(t,
		callNode(sfuID, "calls-1", "sfu", object{"in_use": true, "calls": 2, "devices": 5}),
		callNode(otherSFUID, "calls 2", "sfu", object{"from_init": true, "health": "lost"}),
		callNode(turnID, "turn-1", "turn", nil),
	)
	f.Answer("GET /calls/keys", 200, turnKeys(false))
	f.Answer("DELETE /calls/nodes/{id}", 204, nil)
	_, said := nodes(t, f, exitcode.Conflict, "rm", "calls-1", "--yes")
	assert.Contains(t, said, "calls-1 is in use: 2 calls, 5 devices")
	nodes(t, f, exitcode.Usage, "rm", "calls-1", "--force")
	nodes(t, f, exitcode.Usage, "rm", "calls 2")
	assert.Empty(t, changes(f), "--yes alone never ends calls, nor --force alone")

	_, said = nodes(t, f, exitcode.OK, "rm", "calls-1", "--force", "--yes")
	assert.Contains(t, said, "node calls-1 deleted")
	assert.Contains(t, said, "stop it on its host")
	_, said = nodes(t, f, exitcode.OK, "delete", "calls 2", "--yes")
	assert.Contains(t, said, "INIT_CALLS_NODES")
	_, said = nodes(t, f, exitcode.OK, "delete", "turn-1", "--yes")
	assert.Contains(t, said, "calls.turn_secret")
	var queries []string
	for _, c := range f.Calls() {
		if c.Method == http.MethodDelete {
			queries = append(queries, c.Query)
		}
	}
	assert.Equal(t, []string{"force=true", "", ""}, queries)
}

func TestNodeDeleteRace(t *testing.T) {
	t.Parallel()
	f := withNodes(t, callNode(turnID, "turn-1", "turn", nil))
	f.Answer("GET /calls/keys", 200, turnKeys(true))
	f.Answer("DELETE /calls/nodes/{id}", 409, object{
		"type": "CallNodeInUse", "message": "This call server is in use", "data": object{"relays": 4},
	})
	_, said := nodes(t, f, exitcode.Conflict, "rm", "turn-1", "--yes")
	assert.Contains(t, said, "turn-1 is in use: 4 relays")
	assert.NotContains(t, said, "calls.turn_secret")
}

func TestCallKeys(t *testing.T) {
	t.Parallel()
	f := withNodes(t, callNode(sfuID, "calls-1", "sfu", object{"health": "down"}))
	f.Answer("GET /calls/keys", 200, turnKeys(false))
	f.Answer("POST /calls/keys/room/rotate", 200, object{
		"kind": "room", "rotatable": true, "rotating": false, "previous_valid_until": "2026-12-01T10:00:00Z",
	})
	stdout, _ := nodes(t, f, exitcode.OK, "keys")
	assert.Contains(t, stdout, "being replaced: waiting for calls-1")
	assert.Contains(t, stdout, "turn\t\t\tset by the setting calls.turn_secret")
	nodes(t, f, exitcode.Usage, "keys", "room")

	_, said := nodes(t, f, exitcode.OK, "rotate-key", "room")
	assert.Contains(t, said, "the previous one works until 2026-12-01")
	nodes(t, f, exitcode.Usage, "rotate-key", "room", "--drop-old")
	assert.Equal(t, []string{`{}`}, sent(f, http.MethodPost))
	_, said = nodes(t, f, exitcode.OK, "rotate-key", "room", "--drop-old", "--yes")
	assert.Contains(t, said, "Not connected: calls-1")
	assert.Contains(t, said, "nobody can join its calls")
	assert.Equal(t, `{"drop_old":true}`, sent(f, http.MethodPost)[1])
	nodes(t, f, exitcode.Usage, "rotate-key")
	nodes(t, f, exitcode.Usage, "rotate-key", "calls-1")
}

func TestNodeCompletion(t *testing.T) {
	t.Parallel()
	f := withNodes(t, callNode(sfuID, "calls-1", "sfu", nil))
	for want, args := range map[string][]string{
		"calls-1:sfu, active": {"drain"},
		"turn":                {"create"},
		"room":                {"rotate-key"},
		"sfu":                 {"ls", "--type"},
	} {
		stdout, _ := nodes(t, f, exitcode.OK, append(args, "--generate-shell-completion")...)
		assert.Contains(t, stdout, want, args)
	}
}
