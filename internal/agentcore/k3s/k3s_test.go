package k3s

import (
	"context"
	"errors"
	"strings"
	"testing"

	"panel/internal/agentcore/orchexec"
)

const nsFixture = `{"apiVersion":"v1","kind":"List","items":[
{"metadata":{"name":"default","creationTimestamp":"2026-01-01T00:00:00Z"},"status":{"phase":"Active"}},
{"metadata":{"name":"kube-system","creationTimestamp":"2026-01-01T00:00:00Z"},"status":{"phase":"Active"}}]}`

const nodesFixture = `{"items":[
{"metadata":{"name":"vps-1","creationTimestamp":"2026-01-01T00:00:00Z","labels":{"node-role.kubernetes.io/control-plane":"true","node-role.kubernetes.io/master":"true","kubernetes.io/hostname":"vps-1"}},
 "status":{"conditions":[{"type":"MemoryPressure","status":"False"},{"type":"Ready","status":"True"}],
 "addresses":[{"type":"Hostname","address":"vps-1"},{"type":"InternalIP","address":"10.0.0.2"}],
 "nodeInfo":{"kubeletVersion":"v1.30.4+k3s1","osImage":"Debian GNU/Linux 12"},"capacity":{"cpu":"2","memory":"4025296Ki"}}},
{"metadata":{"name":"vps-2","labels":{}},"status":{"conditions":[{"type":"Ready","status":"Unknown"}],"addresses":[],"nodeInfo":{},"capacity":{}}}]}`

const depsFixture = `{"items":[
{"metadata":{"name":"web","namespace":"default","creationTimestamp":"2026-02-01T10:00:00Z"},
 "spec":{"replicas":3,"template":{"spec":{"containers":[{"image":"nginx:1.25"},{"image":"busybox"}]}}},
 "status":{"replicas":3,"readyReplicas":2,"updatedReplicas":3,"availableReplicas":2}},
{"metadata":{"name":"noreplicas","namespace":"default"},"spec":{"template":{"spec":{"containers":[{"image":"x"}]}}},"status":{}},
{"metadata":{"name":"off","namespace":"apps"},"spec":{"replicas":0,"template":{"spec":{"containers":[]}}},"status":{}}]}`

const podsFixture = `{"items":[
{"metadata":{"name":"web-1","namespace":"default","creationTimestamp":"2026-02-01T10:00:00Z"},
 "spec":{"nodeName":"vps-1","containers":[{"name":"nginx"},{"name":"side"}]},
 "status":{"phase":"Running","podIP":"10.42.0.5","containerStatuses":[
   {"name":"nginx","ready":true,"restartCount":0,"state":{"running":{}}},
   {"name":"side","ready":false,"restartCount":3,"state":{"waiting":{"reason":"CrashLoopBackOff"}}}]}},
{"metadata":{"name":"ok-1","namespace":"default"},"spec":{"nodeName":"vps-1","containers":[{"name":"app"}]},
 "status":{"phase":"Running","containerStatuses":[{"name":"app","ready":true,"restartCount":1,"state":{"running":{}}}]}},
{"metadata":{"name":"job-1","namespace":"jobs"},"spec":{"containers":[{"name":"j"}]},
 "status":{"phase":"Succeeded","containerStatuses":[{"name":"j","ready":false,"restartCount":0,"state":{"terminated":{"reason":"Completed","exitCode":0}}}]}},
{"metadata":{"name":"gone-1","namespace":"default","deletionTimestamp":"2026-02-02T00:00:00Z"},"spec":{"containers":[{"name":"a"}]},
 "status":{"phase":"Running","containerStatuses":[{"name":"a","ready":true,"state":{"running":{}}}]}},
{"metadata":{"name":"init-1","namespace":"default"},"spec":{"containers":[{"name":"a"}],"initContainers":[{"name":"i"}]},
 "status":{"phase":"Pending","initContainerStatuses":[{"name":"i","ready":false,"state":{"waiting":{"reason":"PodInitializing"}}}]}},
{"metadata":{"name":"oom-1","namespace":"default"},"spec":{"containers":[{"name":"a"}]},
 "status":{"phase":"Running","containerStatuses":[{"name":"a","ready":false,"restartCount":9,"state":{"terminated":{"exitCode":137,"signal":9}}}]}}]}`

const svcFixture = `{"items":[
{"metadata":{"name":"kubernetes","namespace":"default"},"spec":{"type":"ClusterIP","clusterIP":"10.43.0.1","ports":[{"port":443,"protocol":"TCP"}]},"status":{"loadBalancer":{}}},
{"metadata":{"name":"traefik","namespace":"kube-system"},"spec":{"type":"LoadBalancer","clusterIP":"10.43.1.1","ports":[{"port":80,"nodePort":30080,"protocol":"TCP"},{"port":443,"nodePort":30443}]},
 "status":{"loadBalancer":{"ingress":[{"ip":"203.0.113.9"}]}}}]}`

const ingFixture = `{"items":[
{"metadata":{"name":"site","namespace":"default","annotations":{"kubernetes.io/ingress.class":"traefik"}},
 "spec":{"tls":[{"hosts":["a.example.com"]}],"rules":[{"host":"a.example.com","http":{"paths":[{"path":"/","backend":{"service":{"name":"web","port":{"number":80}}}},{"path":"/api","backend":{"service":{"name":"api","port":{"name":"http"}}}}]}}]},
 "status":{"loadBalancer":{"ingress":[{"ip":"203.0.113.9"}]}}}]}`

type kcall struct {
	name  string
	args  []string
	stdin string
}

type fakeK struct {
	handler func(s orchexec.Spec) (orchexec.Result, error)
	calls   []kcall
}

func (f *fakeK) run(_ context.Context, s orchexec.Spec) (orchexec.Result, error) {
	f.calls = append(f.calls, kcall{s.Name, s.Args, string(s.Stdin)})
	return f.handler(s)
}

func linuxProbe(files map[string]bool, bins map[string]bool) Probe {
	return Probe{
		GOOS:   "linux",
		Getenv: func(string) string { return "" },
		Exists: func(p string) bool { return files[p] },
		LookPath: func(n string) (string, error) {
			if bins[n] {
				return "/usr/local/bin/" + n, nil
			}
			return "", errors.New("nf")
		},
	}
}

func TestParseK3sVersion(t *testing.T) {
	out := "k3s version v1.30.4+k3s1 (98262b5d)\ngo version go1.22.5\n"
	if got := ParseK3sVersion(out); got != "v1.30.4+k3s1" {
		t.Fatal(got)
	}
	if ParseK3sVersion("nope") != "" {
		t.Fatal("expected empty")
	}
}

func TestInstallScript(t *testing.T) {
	s, err := InstallScript("global", "")
	if err != nil || !strings.Contains(s, "https://get.k3s.io") || strings.Contains(s, "MIRROR") {
		t.Fatalf("global: %q %v", s, err)
	}
	s, err = InstallScript("cn", "v1.30.4+k3s1")
	if err != nil || !strings.Contains(s, "INSTALL_K3S_MIRROR=cn") || !strings.Contains(s, "rancher-mirror.rancher.cn/k3s/k3s-install.sh") || !strings.Contains(s, "INSTALL_K3S_VERSION=v1.30.4+k3s1 sh") {
		t.Fatalf("cn: %q %v", s, err)
	}
	for _, bad := range []string{"1.30", "v1.30.4; rm -rf /", "v1.30.4+k3s1 x", "$(id)"} {
		if _, err := InstallScript("global", bad); err == nil {
			t.Errorf("version %q must be rejected", bad)
		}
	}
}

func TestGetArgs(t *testing.T) {
	cases := []struct {
		kind, ns, want string
		bad            bool
	}{
		{"pods", "", "get pods -o json -A", false},
		{"pods", "all", "get pods -o json -A", false},
		{"pods", "kube-system", "get pods -o json -n kube-system", false},
		{"ingresses", "", "get ingresses.networking.k8s.io -o json -A", false},
		{"nodes", "ignored", "get nodes -o json", false},
		{"namespaces", "", "get namespaces -o json", false},
		{"secrets", "", "", true},
		{"pods", "x; reboot", "", true},
		{"pods", "-A", "", true},
	}
	for _, c := range cases {
		got, err := GetArgs(c.kind, c.ns)
		if c.bad {
			if err == nil {
				t.Errorf("%s/%s should fail", c.kind, c.ns)
			}
			continue
		}
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("%s/%s → %v %v", c.kind, c.ns, got, err)
		}
	}
}

func TestParseNamespacesNodes(t *testing.T) {
	ns, err := ParseNamespaces([]byte(nsFixture))
	if err != nil || len(ns) != 2 || ns[0].Name != "default" || ns[0].Status != "Active" || ns[0].CreatedAt == 0 {
		t.Fatalf("ns: %+v %v", ns, err)
	}
	nodes, err := ParseNodes([]byte(nodesFixture))
	if err != nil || len(nodes) != 2 {
		t.Fatalf("nodes: %+v %v", nodes, err)
	}
	n := nodes[0]
	if !n.Ready || n.Roles != "control-plane,master" || n.InternalIP != "10.0.0.2" || n.Version != "v1.30.4+k3s1" || n.CPU != "2" {
		t.Fatalf("node0: %+v", n)
	}
	if nodes[1].Ready || nodes[1].Status != "Unknown" || nodes[1].Roles != "<none>" {
		t.Fatalf("node1: %+v", nodes[1])
	}
}

func TestParseDeployments(t *testing.T) {
	ds, err := ParseDeployments([]byte(depsFixture))
	if err != nil || len(ds) != 3 {
		t.Fatalf("deps: %+v %v", ds, err)
	}
	if ds[0].Replicas != 3 || ds[0].Ready != 2 || ds[0].Available != 2 || len(ds[0].Images) != 2 || ds[0].Namespace != "default" {
		t.Fatalf("web: %+v", ds[0])
	}
	if ds[1].Replicas != 1 {
		t.Fatalf("omitted replicas default to 1: %+v", ds[1])
	}
	if ds[2].Replicas != 0 || len(ds[2].Images) != 0 {
		t.Fatalf("off: %+v", ds[2])
	}
}

func TestParsePodsStatus(t *testing.T) {
	ps, err := ParsePods([]byte(podsFixture))
	if err != nil || len(ps) != 6 {
		t.Fatalf("pods: %+v %v", ps, err)
	}
	want := []struct {
		status, ready string
		restarts      int
	}{
		{"CrashLoopBackOff", "1/2", 3},
		{"Running", "1/1", 1},
		{"Completed", "0/1", 0},
		{"Terminating", "1/1", 0},
		{"Init:0/1", "0/1", 0},
		{"Signal:9", "0/1", 9},
	}
	for i, w := range want {
		if ps[i].Status != w.status || ps[i].Ready != w.ready || ps[i].Restarts != w.restarts {
			t.Errorf("pod %s: got %s %s %d want %+v", ps[i].Name, ps[i].Status, ps[i].Ready, ps[i].Restarts, w)
		}
	}
	if ps[0].Node != "vps-1" || ps[0].PodIP != "10.42.0.5" || strings.Join(ps[0].Containers, ",") != "nginx,side" {
		t.Fatalf("pod0 meta: %+v", ps[0])
	}
}

func TestParseServicesIngresses(t *testing.T) {
	ss, err := ParseServices([]byte(svcFixture))
	if err != nil || len(ss) != 2 {
		t.Fatalf("svc: %+v %v", ss, err)
	}
	if ss[0].ExternalIP != "<none>" || ss[0].Ports != "443/TCP" {
		t.Fatalf("svc0: %+v", ss[0])
	}
	if ss[1].Type != "LoadBalancer" || ss[1].ExternalIP != "203.0.113.9" || ss[1].Ports != "80:30080/TCP,443:30443/TCP" {
		t.Fatalf("svc1: %+v", ss[1])
	}
	ing, err := ParseIngresses([]byte(ingFixture))
	if err != nil || len(ing) != 1 {
		t.Fatalf("ing: %+v %v", ing, err)
	}
	i := ing[0]
	if i.Class != "traefik" || !i.TLS || i.Address != "203.0.113.9" || len(i.Hosts) != 1 || len(i.Paths) != 2 || i.Paths[0] != "/ → web:80" || i.Paths[1] != "/api → api:http" {
		t.Fatalf("ingress: %+v", i)
	}
	if _, err := ParsePods([]byte("not json")); err == nil {
		t.Fatal("bad json must error")
	}
}

func TestSummarize(t *testing.T) {
	ns, _ := ParseNamespaces([]byte(nsFixture))
	nodes, _ := ParseNodes([]byte(nodesFixture))
	deps, _ := ParseDeployments([]byte(depsFixture))
	pods, _ := ParsePods([]byte(podsFixture))
	svcs, _ := ParseServices([]byte(svcFixture))
	ings, _ := ParseIngresses([]byte(ingFixture))
	o := Summarize(ns, nodes, deps, pods, svcs, ings)
	if o.Namespaces != 2 || o.Nodes != 2 || o.NodesReady != 1 || o.Deployments != 3 || o.DeploymentsReady != 1 {
		t.Fatalf("counts: %+v", o)
	}
	if o.Pods != 6 || o.PodsRunning != 1 || len(o.Problems) != 4 || o.Services != 2 || o.Ingresses != 1 {
		t.Fatalf("pods: %+v", o)
	}
}

func TestArgBuildersRejectInjection(t *testing.T) {
	if a, err := PodLogsArgs("default", "web-1", "nginx", 0, true); err != nil || strings.Join(a, " ") != "logs -n default --tail=200 --timestamps --previous -c nginx web-1" {
		t.Fatalf("logs: %v %v", a, err)
	}
	if a, _ := PodLogsArgs("default", "web-1", "", 99999, false); a[3] != "--tail=5000" {
		t.Fatalf("tail clamp: %v", a)
	}
	if a, err := ScaleArgs("default", "web", 4); err != nil || strings.Join(a, " ") != "scale -n default --replicas=4 deployment/web" {
		t.Fatalf("scale: %v %v", a, err)
	}
	if a, err := RolloutRestartArgs("default", "web"); err != nil || strings.Join(a, " ") != "rollout restart -n default deployment/web" {
		t.Fatalf("restart: %v %v", a, err)
	}
	if a, err := DeletePodArgs("default", "web-1"); err != nil || strings.Join(a, " ") != "delete pod -n default --wait=false web-1" {
		t.Fatalf("delete: %v %v", a, err)
	}
	bads := []string{"", "-n", "--all", "Web", "a b", "a;b", "../x", "a/b", "x\nrm"}
	for _, b := range bads {
		if _, err := DeletePodArgs("default", b); err == nil {
			t.Errorf("pod %q must be rejected", b)
		}
		if _, err := ScaleArgs(b, "web", 1); err == nil {
			t.Errorf("ns %q must be rejected", b)
		}
	}
	if _, err := ScaleArgs("default", "web", -1); err == nil {
		t.Fatal("negative replicas")
	}
	if _, err := PodLogsArgs("default", "web-1", "--all-containers", 1, false); err == nil {
		t.Fatal("container flag injection")
	}
}

func TestDetectStates(t *testing.T) {
	ctx := context.Background()
	// Windows / non-linux: structured unsupported.
	m := NewManagerWithRunner((&fakeK{handler: func(orchexec.Spec) (orchexec.Result, error) { return orchexec.Result{}, errors.New("x") }}).run, Probe{GOOS: "windows"})
	if st := m.Detect(ctx); st.Supported || st.ReasonCode != "unsupported_os" || st.Installed {
		t.Fatalf("windows: %+v", st)
	}
	// Linux, nothing installed.
	m = NewManagerWithRunner((&fakeK{handler: func(orchexec.Spec) (orchexec.Result, error) { return orchexec.Result{}, errors.New("x") }}).run, linuxProbe(nil, nil))
	if st := m.Detect(ctx); !st.Supported || st.Installed || st.ReasonCode != "not_installed" {
		t.Fatalf("not installed: %+v", st)
	}
	// Installed server, API ready.
	fk := &fakeK{handler: func(s orchexec.Spec) (orchexec.Result, error) {
		switch {
		case len(s.Args) > 0 && s.Args[0] == "--version":
			return orchexec.Result{Stdout: []byte("k3s version v1.30.4+k3s1 (abc)\n")}, nil
		case s.Name == "systemctl":
			return orchexec.Result{Stdout: []byte("active\n")}, nil
		case len(s.Args) > 2 && s.Args[2] == "get":
			return orchexec.Result{Stdout: []byte("ok")}, nil
		}
		return orchexec.Result{}, errors.New("unexpected")
	}}
	m = NewManagerWithRunner(fk.run, linuxProbe(map[string]bool{KubeconfigPath: true, "/etc/systemd/system/k3s.service": true}, map[string]bool{"k3s": true}))
	st := m.Detect(ctx)
	if !st.Installed || st.Role != "server" || st.Version != "v1.30.4+k3s1" || st.CLI != "k3s kubectl" || !st.Reachable || st.ServiceState != "active" || st.Kubeconfig != KubeconfigPath {
		t.Fatalf("server: %+v", st)
	}
	var sawReadyz bool
	for _, c := range fk.calls {
		if c.name == "/usr/local/bin/k3s" && len(c.args) >= 3 && c.args[0] == "kubectl" && c.args[2] == "get" && c.args[3] == "--raw=/readyz" {
			sawReadyz = true
		}
	}
	if !sawReadyz {
		t.Fatalf("readyz probe via k3s kubectl not issued: %+v", fk.calls)
	}
	// Agent-only node.
	m = NewManagerWithRunner((&fakeK{handler: func(orchexec.Spec) (orchexec.Result, error) { return orchexec.Result{}, errors.New("x") }}).run,
		linuxProbe(map[string]bool{"/etc/systemd/system/k3s-agent.service": true}, map[string]bool{"k3s": true}))
	if st := m.Detect(ctx); st.Role != "agent" || st.ReasonCode != "agent_only" || st.Reachable {
		t.Fatalf("agent: %+v", st)
	}
	// Unit file exists but no k3s binary and no kubectl.
	m = NewManagerWithRunner((&fakeK{handler: func(orchexec.Spec) (orchexec.Result, error) { return orchexec.Result{}, errors.New("x") }}).run,
		linuxProbe(map[string]bool{KubeconfigPath: true}, nil))
	if st := m.Detect(ctx); st.ReasonCode != "no_kubectl" {
		t.Fatalf("no kubectl: %+v", st)
	}
	// API down.
	m = NewManagerWithRunner((&fakeK{handler: func(s orchexec.Spec) (orchexec.Result, error) {
		return orchexec.Result{}, errors.New("The connection to the server was refused")
	}}).run, linuxProbe(map[string]bool{KubeconfigPath: true}, map[string]bool{"kubectl": true}))
	if st := m.Detect(ctx); st.ReasonCode != "api_unreachable" || st.Reachable || st.CLI != "kubectl" || st.Error == "" {
		t.Fatalf("api down: %+v", st)
	}
}

func TestKubectlBaseUsesKubeconfigForPlainKubectl(t *testing.T) {
	m := NewManagerWithRunner(nil, linuxProbe(map[string]bool{KubeconfigPath: true}, map[string]bool{"kubectl": true}))
	name, base, label, ok := m.kubectlBase()
	if !ok || label != "kubectl" || name != "/usr/local/bin/kubectl" || strings.Join(base, " ") != "--kubeconfig "+KubeconfigPath {
		t.Fatalf("%q %v %q %v", name, base, label, ok)
	}
	args := BuildKubectlArgs(base, "get", "pods")
	if strings.Join(args, " ") != "--kubeconfig "+KubeconfigPath+" --request-timeout=20s get pods" {
		t.Fatalf("%v", args)
	}
}

func TestApplyDryRunThenReal(t *testing.T) {
	ctx := context.Background()
	fk := &fakeK{handler: func(s orchexec.Spec) (orchexec.Result, error) {
		if strings.Contains(strings.Join(s.Args, " "), "--dry-run=server") {
			return orchexec.Result{Stdout: []byte("deployment.apps/web configured (server dry run)\n")}, nil
		}
		return orchexec.Result{Stdout: []byte("deployment.apps/web configured\n")}, nil
	}}
	m := NewManagerWithRunner(fk.run, linuxProbe(nil, map[string]bool{"k3s": true}))
	res, err := m.Apply(ctx, "kind: Deployment", "apps", false)
	if err != nil || !res.Applied || !strings.Contains(res.DryRunOutput, "server dry run") || res.Output != "deployment.apps/web configured" {
		t.Fatalf("apply: %+v %v", res, err)
	}
	if len(fk.calls) != 2 || !strings.Contains(strings.Join(fk.calls[0].args, " "), "--dry-run=server") || strings.Contains(strings.Join(fk.calls[1].args, " "), "dry-run") {
		t.Fatalf("order: %+v", fk.calls)
	}
	if fk.calls[0].stdin != "kind: Deployment" || fk.calls[1].stdin != "kind: Deployment" {
		t.Fatal("manifest must be sent via stdin")
	}
	if !strings.Contains(strings.Join(fk.calls[1].args, " "), "apply -f - -n apps") {
		t.Fatalf("real args: %v", fk.calls[1].args)
	}

	// dry-run only
	fk.calls = nil
	res, err = m.Apply(ctx, "x: 1", "", true)
	if err != nil || res.Applied || len(fk.calls) != 1 {
		t.Fatalf("dry only: %+v %v calls=%d", res, err, len(fk.calls))
	}

	// failing precheck prevents apply
	bad := &fakeK{handler: func(s orchexec.Spec) (orchexec.Result, error) {
		return orchexec.Result{Stdout: []byte("error: unable to recognize")}, &orchexec.CmdError{Name: "k3s", ExitCode: 1, Output: "error: unable to recognize"}
	}}
	m = NewManagerWithRunner(bad.run, linuxProbe(nil, map[string]bool{"k3s": true}))
	res, err = m.Apply(ctx, "x: 1", "", false)
	if err == nil || res.Applied || len(bad.calls) != 1 || !strings.Contains(err.Error(), "dry-run=server failed") {
		t.Fatalf("precheck failure: %+v %v calls=%d", res, err, len(bad.calls))
	}
	if _, err := m.Apply(ctx, "   ", "", true); err == nil {
		t.Fatal("empty yaml must fail")
	}
	if _, err := m.Apply(ctx, strings.Repeat("a", MaxYAMLBytes+1), "", true); err == nil {
		t.Fatal("oversized yaml must fail")
	}
	if _, err := m.Apply(ctx, "x: 1", "bad ns", true); err == nil {
		t.Fatal("bad namespace must fail")
	}
}

func TestOperationsNotReadyWhenUnsupported(t *testing.T) {
	m := NewManagerWithRunner(nil, Probe{GOOS: "windows"})
	if _, err := m.List(context.Background(), "pods", ""); !errors.Is(err, ErrNotReady) {
		t.Fatalf("list: %v", err)
	}
	if _, err := m.ScaleDeployment(context.Background(), "default", "web", 1); !errors.Is(err, ErrNotReady) {
		t.Fatalf("scale: %v", err)
	}
}
