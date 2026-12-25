package swarm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"panel/internal/agentcore/orchexec"
)

const swarmInfoActiveManager = `{"NodeID":"x1y2z3abcdef","NodeAddr":"10.0.0.5","LocalNodeState":"active","ControlAvailable":true,"Error":"","RemoteManagers":[{"NodeID":"x1y2z3abcdef","Addr":"10.0.0.5:2377"}],"Nodes":3,"Managers":1,"Cluster":{"ID":"c1"}}`
const swarmInfoWorker = `{"NodeID":"w1","NodeAddr":"10.0.0.6","LocalNodeState":"active","ControlAvailable":false,"Error":"","Nodes":0,"Managers":0}`
const swarmInfoInactive = `{"NodeID":"","NodeAddr":"","LocalNodeState":"inactive","ControlAvailable":false,"Error":"","RemoteManagers":null}`

const nodeLsFixture = `{"Availability":"Active","EngineVersion":"26.1.4","Hostname":"mgr-1","ID":"x1y2z3abcdef","ManagerStatus":"Leader","Self":true,"Status":"Ready","TLSStatus":"Ready"}
{"Availability":"Active","EngineVersion":"26.1.4","Hostname":"wk-1","ID":"w1w1w1w1w1w1","ManagerStatus":"","Self":false,"Status":"Ready","TLSStatus":"Ready"}
{"Availability":"Drain","EngineVersion":"25.0.1","Hostname":"wk-2","ID":"w2w2w2w2w2w2 *","ManagerStatus":"","Self":"","Status":"Down","TLSStatus":"Ready"}
`

const serviceLsFixture = `{"ID":"abc123def456","Image":"nginx:1.25@sha256:deadbeef","Mode":"replicated","Name":"web_nginx","Ports":"*:8080->80/tcp","Replicas":"2/3"}
{"ID":"fff000fff000","Image":"prom/node-exporter:latest","Mode":"global","Name":"mon_exporter","Ports":"","Replicas":"3/3"}
`

const serviceInspectFixture = `{"ID":"abc123def456full","UpdatedAt":"2026-01-02T03:04:05Z","Spec":{"Name":"web_nginx","Labels":{"com.docker.stack.namespace":"web"},"Mode":{"Replicated":{"Replicas":3}},"TaskTemplate":{"ContainerSpec":{"Image":"nginx:1.25@sha256:deadbeef"}}},"Endpoint":{"Ports":[{"Protocol":"tcp","TargetPort":80,"PublishedPort":8080,"PublishMode":"ingress"}]},"UpdateStatus":{"State":"updating","Message":"update in progress"}}
{"ID":"fff000fff000full","UpdatedAt":"2026-01-02T03:04:05Z","Spec":{"Name":"mon_exporter","Labels":{},"Mode":{"Global":{}},"TaskTemplate":{"ContainerSpec":{"Image":"prom/node-exporter:latest"}}},"Endpoint":{}}
`

const taskPsFixture = `{"CurrentState":"Running 5 minutes ago","DesiredState":"Running","Error":"","ID":"t1t1t1","Image":"nginx:1.25@sha256:deadbeef","Name":"web_nginx.1","Node":"wk-1","Ports":""}
{"CurrentState":"Failed 2 minutes ago","DesiredState":"Shutdown","Error":"task: non-zero exit (1)","ID":"t2t2t2","Image":"nginx:1.25","Name":"web_nginx.2","Node":"wk-2","Ports":""}
`

type call struct {
	args []string
	spec orchexec.Spec
}

type fakeRunner struct {
	out   map[string]string // joined args prefix → stdout
	errs  map[string]error
	calls []call
}

func (f *fakeRunner) run(_ context.Context, s orchexec.Spec) (orchexec.Result, error) {
	f.calls = append(f.calls, call{args: s.Args, spec: s})
	key := strings.Join(s.Args, " ")
	for prefix, err := range f.errs {
		if strings.HasPrefix(key, prefix) {
			return orchexec.Result{}, err
		}
	}
	for prefix, out := range f.out {
		if strings.HasPrefix(key, prefix) {
			return orchexec.Result{Stdout: []byte(out)}, nil
		}
	}
	return orchexec.Result{}, errors.New("unexpected command: " + key)
}

func managerRunner() *fakeRunner {
	return &fakeRunner{out: map[string]string{
		"info --format {{json .Swarm}}":  swarmInfoActiveManager,
		"node ls":                        nodeLsFixture,
		"service ls --format {{json .}}": serviceLsFixture,
		"service ls --format {{.Name}}":  "web_nginx\nmon_exporter\n",
		"service inspect":                serviceInspectFixture,
		"service ps":                     taskPsFixture,
		"service scale":                  "web_nginx scaled to 5\n",
		"service update":                 "web_nginx\n",
		"service rm":                     "web_nginx\n",
		"service logs":                   "2026-01-01T00:00:00Z web.1 | hello\n",
		"stack ls":                       `{"Name":"web","Orchestrator":"Swarm","Services":"2"}` + "\n",
		"stack deploy":                   "Creating service web_nginx\n",
		"stack rm":                       "Removing service web_nginx\n",
	}}
}

func TestParseSwarmInfo(t *testing.T) {
	st, err := ParseSwarmInfo([]byte(swarmInfoActiveManager))
	if err != nil || !st.Active() || !st.IsManager || st.Nodes != 3 || st.Managers != 1 || st.NodeAddr != "10.0.0.5" {
		t.Fatalf("manager: %+v %v", st, err)
	}
	st, _ = ParseSwarmInfo([]byte(swarmInfoWorker))
	if !st.Active() || st.IsManager {
		t.Fatalf("worker: %+v", st)
	}
	st, _ = ParseSwarmInfo([]byte(swarmInfoInactive))
	if st.State != StateInactive || st.Active() {
		t.Fatalf("inactive: %+v", st)
	}
	st, _ = ParseSwarmInfo([]byte("null"))
	if st.State != StateInactive {
		t.Fatalf("null: %+v", st)
	}
	if _, err := ParseSwarmInfo([]byte("{broken")); err == nil {
		t.Fatal("broken json must fail")
	}
}

func TestDetectStates(t *testing.T) {
	ctx := context.Background()
	m := NewManagerWithRunner(managerRunner().run)
	if st := m.Detect(ctx); !st.Active() || !st.IsManager || len(st.Hints) != 0 {
		t.Fatalf("active: %+v", st)
	}
	m = NewManagerWithRunner((&fakeRunner{out: map[string]string{"info": swarmInfoInactive}}).run)
	if st := m.Detect(ctx); st.State != StateInactive || len(st.Hints) == 0 || !st.Installed {
		t.Fatalf("inactive: %+v", st)
	}
	m = NewManagerWithRunner((&fakeRunner{errs: map[string]error{"info": orchexec.ErrNotInstalled}}).run)
	if st := m.Detect(ctx); st.State != StateUnavailable || st.Installed || st.ReasonCode != "cli_missing" {
		t.Fatalf("missing cli: %+v", st)
	}
	m = NewManagerWithRunner((&fakeRunner{errs: map[string]error{"info": errors.New("Cannot connect to the Docker daemon")}}).run)
	if st := m.Detect(ctx); st.ReasonCode != "daemon_unreachable" || !st.Installed {
		t.Fatalf("daemon down: %+v", st)
	}
}

func TestParseNodes(t *testing.T) {
	nodes, err := ParseNodes([]byte(nodeLsFixture))
	if err != nil || len(nodes) != 3 {
		t.Fatalf("nodes: %v %v", nodes, err)
	}
	if !nodes[0].Self || nodes[0].ManagerStatus != "Leader" || nodes[1].Self {
		t.Fatalf("self/leader: %+v", nodes[:2])
	}
	if nodes[2].ID != "w2w2w2w2w2w2" || !nodes[2].Self || nodes[2].Availability != "Drain" || nodes[2].Status != "Down" {
		t.Fatalf("legacy star id: %+v", nodes[2])
	}
}

func TestParseReplicas(t *testing.T) {
	for in, want := range map[string][2]int{"2/3": {2, 3}, "0/0": {0, 0}, "3/5 (max 1 per node)": {3, 5}} {
		r, d, ok := ParseReplicas(in)
		if !ok || r != want[0] || d != want[1] {
			t.Errorf("%q → %d/%d %v", in, r, d, ok)
		}
	}
	if _, _, ok := ParseReplicas("global"); ok {
		t.Fatal("global has no ratio")
	}
}

func TestListServicesMergesInspect(t *testing.T) {
	m := NewManagerWithRunner(managerRunner().run)
	list, err := m.ListServices(context.Background())
	if err != nil || len(list) != 2 {
		t.Fatalf("list: %v %v", list, err)
	}
	// sorted by name: mon_exporter, web_nginx
	web := list[1]
	if web.Name != "web_nginx" || web.Running != 2 || web.Desired != 3 || web.Image != "nginx:1.25" {
		t.Fatalf("web: %+v", web)
	}
	if web.UpdateState != "updating" || web.Stack != "web" || len(web.Ports) != 1 || web.Ports[0].PublishedPort != 8080 {
		t.Fatalf("web inspect merge: %+v", web)
	}
	if list[0].Mode != "global" || list[0].Stack != "" || list[0].Ports == nil {
		t.Fatalf("global: %+v", list[0])
	}
}

func TestListTasks(t *testing.T) {
	fr := managerRunner()
	m := NewManagerWithRunner(fr.run)
	tasks, err := m.ListTasks(context.Background(), "")
	if err != nil || len(tasks) != 2 {
		t.Fatalf("tasks: %v %v", tasks, err)
	}
	if tasks[0].Service != "web_nginx" || tasks[1].Error == "" || tasks[0].Image != "nginx:1.25" {
		t.Fatalf("task parse: %+v", tasks)
	}
	last := fr.calls[len(fr.calls)-1].args
	if strings.Join(last[len(last)-2:], ",") != "web_nginx,mon_exporter" {
		t.Fatalf("service ps should receive all services: %v", last)
	}
	if _, err := m.ListTasks(context.Background(), "bad name; rm -rf"); err == nil {
		t.Fatal("invalid service must be rejected")
	}
}

func TestCommandBuilders(t *testing.T) {
	if got := strings.Join(ScaleArgs("web", 5), " "); got != "service scale --detach web=5" {
		t.Fatal(got)
	}
	if got := strings.Join(RestartArgs("web"), " "); got != "service update --force --detach web" {
		t.Fatal(got)
	}
	if got := strings.Join(LogsArgs("web", 0), " "); got != "service logs --tail 200 --timestamps --no-trunc web" {
		t.Fatal(got)
	}
	if got := LogsArgs("web", 99999); got[3] != "5000" {
		t.Fatalf("tail clamp: %v", got)
	}
	got := strings.Join(StackDeployArgs("s", "/tmp/c.yml", true, true), " ")
	if got != "stack deploy --compose-file /tmp/c.yml --prune --with-registry-auth s" {
		t.Fatal(got)
	}
	if got := strings.Join(StackRemoveArgs("s"), " "); got != "stack rm s" {
		t.Fatal(got)
	}
}

func TestValidation(t *testing.T) {
	for _, bad := range []string{"", "-x", "a b", "a;b", "$(id)", "a/b", strings.Repeat("a", 200)} {
		if _, err := ValidateServiceRef(bad); err == nil {
			t.Errorf("service %q should be invalid", bad)
		}
	}
	for _, ok := range []string{"web", "web_nginx", "a.b-c", "abcdefghijklmnopqrstuvwxy"} {
		if _, err := ValidateServiceRef(ok); err != nil {
			t.Errorf("service %q should be valid: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "a.b", "-s", "s s", "s/../x"} {
		if _, err := ValidateStackName(bad); err == nil {
			t.Errorf("stack %q should be invalid", bad)
		}
	}
	if ValidateReplicas(-1) == nil || ValidateReplicas(1001) == nil || ValidateReplicas(0) != nil || ValidateReplicas(1000) != nil {
		t.Fatal("replica bounds")
	}
}

func TestMutationsRequireManager(t *testing.T) {
	ctx := context.Background()
	fr := &fakeRunner{out: map[string]string{"info": swarmInfoWorker}}
	m := NewManagerWithRunner(fr.run)
	if _, err := m.Scale(ctx, "web", 2); !errors.Is(err, ErrNotManager) {
		t.Fatalf("worker scale: %v", err)
	}
	fr = &fakeRunner{out: map[string]string{"info": swarmInfoInactive}}
	m = NewManagerWithRunner(fr.run)
	if err := m.Remove(ctx, "web"); !errors.Is(err, ErrNotActive) {
		t.Fatalf("inactive rm: %v", err)
	}
	for _, c := range fr.calls {
		if c.args[0] != "info" {
			t.Fatalf("no mutating command may run: %v", c.args)
		}
	}
}

func TestScaleRestartRemoveLogs(t *testing.T) {
	ctx := context.Background()
	fr := managerRunner()
	m := NewManagerWithRunner(fr.run)
	if out, err := m.Scale(ctx, "web_nginx", 5); err != nil || !strings.Contains(out, "scaled") {
		t.Fatalf("scale: %q %v", out, err)
	}
	if _, err := m.Scale(ctx, "web_nginx", 5000); err == nil {
		t.Fatal("scale out of range")
	}
	if _, err := m.Restart(ctx, "web_nginx"); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove(ctx, "web_nginx"); err != nil {
		t.Fatal(err)
	}
	logs, err := m.Logs(ctx, "web_nginx", 50)
	if err != nil || !strings.Contains(logs, "hello") {
		t.Fatalf("logs: %q %v", logs, err)
	}
	var sawLogs bool
	for _, c := range fr.calls {
		if len(c.args) > 1 && c.args[1] == "logs" {
			sawLogs = true
			if !c.spec.Combine {
				t.Fatal("service logs should merge stderr")
			}
		}
	}
	if !sawLogs {
		t.Fatal("logs call not seen")
	}
}

func TestStacks(t *testing.T) {
	ctx := context.Background()
	fr := managerRunner()
	m := NewManagerWithRunner(fr.run)
	st, err := m.ListStacks(ctx)
	if err != nil || len(st) != 1 || st[0].Name != "web" || st[0].Services != 2 || st[0].Orchestrator != "Swarm" {
		t.Fatalf("stacks: %+v %v", st, err)
	}
	out, err := m.DeployStack(ctx, StackDeploySpec{Name: "web", ComposeYAML: "version: '3.8'\nservices: {}\n", Env: []string{"TAG=1.2", "# c", ""}, Prune: true})
	if err != nil || !strings.Contains(out, "Creating") {
		t.Fatalf("deploy: %q %v", out, err)
	}
	var deploy call
	for _, c := range fr.calls {
		if len(c.args) > 1 && c.args[1] == "deploy" {
			deploy = c
		}
	}
	if deploy.args == nil || deploy.args[2] != "--compose-file" || deploy.args[len(deploy.args)-1] != "web" {
		t.Fatalf("deploy args: %v", deploy.args)
	}
	if len(deploy.spec.Env) != 1 || deploy.spec.Env[0] != "TAG=1.2" {
		t.Fatalf("env passthrough: %v", deploy.spec.Env)
	}
	if _, statErr := os.Stat(filepath.Dir(deploy.args[3])); !os.IsNotExist(statErr) {
		t.Fatal("temp compose dir must be removed after deploy")
	}
	if _, err := m.RemoveStack(ctx, "web"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.RemoveStack(ctx, "web;rm"); err == nil {
		t.Fatal("invalid stack name")
	}
}

func TestValidateStackSpec(t *testing.T) {
	cases := []StackDeploySpec{
		{Name: "bad name", ComposeYAML: "x"},
		{Name: "ok", ComposeYAML: "  "},
		{Name: "ok", ComposeYAML: strings.Repeat("a", MaxComposeBytes+1)},
		{Name: "ok", ComposeYAML: "a\x00b"},
		{Name: "ok", ComposeYAML: "x", Env: []string{"1BAD=1"}},
		{Name: "ok", ComposeYAML: "x", Env: []string{"NOEQUALS"}},
	}
	for i, c := range cases {
		if _, err := ValidateStackSpec(c); err == nil {
			t.Errorf("case %d should fail", i)
		}
	}
}
