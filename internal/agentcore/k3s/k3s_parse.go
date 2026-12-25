package k3s

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ---------------------------------------------------------------- item types

type NamespaceItem struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"created_at"`
}

type NodeItem struct {
	Name       string `json:"name"`
	Ready      bool   `json:"ready"`
	Status     string `json:"status"`
	Roles      string `json:"roles"`
	Version    string `json:"version"`
	InternalIP string `json:"internal_ip"`
	OS         string `json:"os"`
	CPU        string `json:"cpu"`
	Memory     string `json:"memory"`
	CreatedAt  int64  `json:"created_at"`
}

type DeploymentItem struct {
	Namespace string   `json:"namespace"`
	Name      string   `json:"name"`
	Replicas  int      `json:"replicas"`
	Ready     int      `json:"ready"`
	Updated   int      `json:"updated"`
	Available int      `json:"available"`
	Images    []string `json:"images"`
	CreatedAt int64    `json:"created_at"`
}

type PodItem struct {
	Namespace  string   `json:"namespace"`
	Name       string   `json:"name"`
	Ready      string   `json:"ready"`
	Status     string   `json:"status"`
	Restarts   int      `json:"restarts"`
	Node       string   `json:"node"`
	PodIP      string   `json:"pod_ip"`
	Containers []string `json:"containers"`
	CreatedAt  int64    `json:"created_at"`
}

type ServiceItem struct {
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	ClusterIP  string `json:"cluster_ip"`
	ExternalIP string `json:"external_ip"`
	Ports      string `json:"ports"`
	CreatedAt  int64  `json:"created_at"`
}

type IngressItem struct {
	Namespace string   `json:"namespace"`
	Name      string   `json:"name"`
	Class     string   `json:"class"`
	Hosts     []string `json:"hosts"`
	Paths     []string `json:"paths"`
	Address   string   `json:"address"`
	TLS       bool     `json:"tls"`
	CreatedAt int64    `json:"created_at"`
}

// ---------------------------------------------------------------- raw shapes

type rawMeta struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace"`
	CreationTimestamp string            `json:"creationTimestamp"`
	DeletionTimestamp string            `json:"deletionTimestamp"`
	Labels            map[string]string `json:"labels"`
	Annotations       map[string]string `json:"annotations"`
}

func (m rawMeta) created() int64 {
	if t, err := time.Parse(time.RFC3339, m.CreationTimestamp); err == nil {
		return t.Unix()
	}
	return 0
}

func decodeItems(b []byte) ([]json.RawMessage, error) {
	var list struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, fmt.Errorf("parse kubectl json: %w", err)
	}
	return list.Items, nil
}

func decodeEach[T any](b []byte) ([]T, error) {
	items, err := decodeItems(b)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(items))
	for _, it := range items {
		var v T
		if err := json.Unmarshal(it, &v); err != nil {
			return nil, fmt.Errorf("parse kubectl item: %w", err)
		}
		out = append(out, v)
	}
	return out, nil
}

// ---------------------------------------------------------------- namespaces / nodes

func ParseNamespaces(b []byte) ([]NamespaceItem, error) {
	type raw struct {
		Metadata rawMeta `json:"metadata"`
		Status   struct {
			Phase string `json:"phase"`
		} `json:"status"`
	}
	rs, err := decodeEach[raw](b)
	if err != nil {
		return nil, err
	}
	out := make([]NamespaceItem, 0, len(rs))
	for _, r := range rs {
		out = append(out, NamespaceItem{Name: r.Metadata.Name, Status: r.Status.Phase, CreatedAt: r.Metadata.created()})
	}
	return out, nil
}

func ParseNodes(b []byte) ([]NodeItem, error) {
	type raw struct {
		Metadata rawMeta `json:"metadata"`
		Status   struct {
			Conditions []struct {
				Type   string `json:"type"`
				Status string `json:"status"`
			} `json:"conditions"`
			Addresses []struct {
				Type    string `json:"type"`
				Address string `json:"address"`
			} `json:"addresses"`
			NodeInfo struct {
				KubeletVersion string `json:"kubeletVersion"`
				OSImage        string `json:"osImage"`
			} `json:"nodeInfo"`
			Capacity map[string]string `json:"capacity"`
		} `json:"status"`
	}
	rs, err := decodeEach[raw](b)
	if err != nil {
		return nil, err
	}
	out := make([]NodeItem, 0, len(rs))
	for _, r := range rs {
		n := NodeItem{
			Name: r.Metadata.Name, Version: r.Status.NodeInfo.KubeletVersion, OS: r.Status.NodeInfo.OSImage,
			CPU: r.Status.Capacity["cpu"], Memory: r.Status.Capacity["memory"], CreatedAt: r.Metadata.created(),
			Status: "NotReady",
		}
		for _, c := range r.Status.Conditions {
			if c.Type == "Ready" {
				if c.Status == "True" {
					n.Ready, n.Status = true, "Ready"
				} else if c.Status == "Unknown" {
					n.Status = "Unknown"
				}
			}
		}
		for _, a := range r.Status.Addresses {
			if a.Type == "InternalIP" {
				n.InternalIP = a.Address
				break
			}
		}
		var roles []string
		for k := range r.Metadata.Labels {
			if role, ok := strings.CutPrefix(k, "node-role.kubernetes.io/"); ok && role != "" {
				roles = append(roles, role)
			}
		}
		sort.Strings(roles)
		n.Roles = strings.Join(roles, ",")
		if n.Roles == "" {
			n.Roles = "<none>"
		}
		out = append(out, n)
	}
	return out, nil
}

// ---------------------------------------------------------------- workloads

func ParseDeployments(b []byte) ([]DeploymentItem, error) {
	type raw struct {
		Metadata rawMeta `json:"metadata"`
		Spec     struct {
			Replicas *int `json:"replicas"`
			Template struct {
				Spec struct {
					Containers []struct {
						Image string `json:"image"`
					} `json:"containers"`
				} `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
		Status struct {
			Replicas          int `json:"replicas"`
			ReadyReplicas     int `json:"readyReplicas"`
			UpdatedReplicas   int `json:"updatedReplicas"`
			AvailableReplicas int `json:"availableReplicas"`
		} `json:"status"`
	}
	rs, err := decodeEach[raw](b)
	if err != nil {
		return nil, err
	}
	out := make([]DeploymentItem, 0, len(rs))
	for _, r := range rs {
		desired := 1 // Kubernetes defaults spec.replicas to 1 when omitted
		if r.Spec.Replicas != nil {
			desired = *r.Spec.Replicas
		}
		d := DeploymentItem{
			Namespace: r.Metadata.Namespace, Name: r.Metadata.Name, Replicas: desired,
			Ready: r.Status.ReadyReplicas, Updated: r.Status.UpdatedReplicas, Available: r.Status.AvailableReplicas,
			Images: []string{}, CreatedAt: r.Metadata.created(),
		}
		for _, c := range r.Spec.Template.Spec.Containers {
			d.Images = append(d.Images, c.Image)
		}
		out = append(out, d)
	}
	return out, nil
}

type containerStatus struct {
	Name         string `json:"name"`
	Ready        bool   `json:"ready"`
	RestartCount int    `json:"restartCount"`
	State        struct {
		Waiting *struct {
			Reason string `json:"reason"`
		} `json:"waiting"`
		Terminated *struct {
			Reason   string `json:"reason"`
			ExitCode int    `json:"exitCode"`
			Signal   int    `json:"signal"`
		} `json:"terminated"`
		Running *struct{} `json:"running"`
	} `json:"state"`
}

type rawPod struct {
	Metadata rawMeta `json:"metadata"`
	Spec     struct {
		NodeName   string `json:"nodeName"`
		Containers []struct {
			Name string `json:"name"`
		} `json:"containers"`
		InitContainers []struct {
			Name string `json:"name"`
		} `json:"initContainers"`
	} `json:"spec"`
	Status struct {
		Phase                 string            `json:"phase"`
		Reason                string            `json:"reason"`
		PodIP                 string            `json:"podIP"`
		InitContainerStatuses []containerStatus `json:"initContainerStatuses"`
		ContainerStatuses     []containerStatus `json:"containerStatuses"`
	} `json:"status"`
}

// podStatus mirrors the STATUS column of `kubectl get pods`.
func podStatus(p rawPod) string {
	reason := p.Status.Phase
	if p.Status.Reason != "" {
		reason = p.Status.Reason
	}
	initializing := false
	for i, c := range p.Status.InitContainerStatuses {
		switch {
		case c.State.Terminated != nil && c.State.Terminated.ExitCode == 0:
			continue
		case c.State.Terminated != nil:
			t := c.State.Terminated
			switch {
			case t.Reason != "":
				reason = "Init:" + t.Reason
			case t.Signal != 0:
				reason = fmt.Sprintf("Init:Signal:%d", t.Signal)
			default:
				reason = fmt.Sprintf("Init:ExitCode:%d", t.ExitCode)
			}
		case c.State.Waiting != nil && c.State.Waiting.Reason != "" && c.State.Waiting.Reason != "PodInitializing":
			reason = "Init:" + c.State.Waiting.Reason
		default:
			reason = fmt.Sprintf("Init:%d/%d", i, len(p.Spec.InitContainers))
		}
		initializing = true
		break
	}
	if !initializing {
		hasRunning := false
		for i := len(p.Status.ContainerStatuses) - 1; i >= 0; i-- {
			c := p.Status.ContainerStatuses[i]
			switch {
			case c.State.Waiting != nil && c.State.Waiting.Reason != "":
				reason = c.State.Waiting.Reason
			case c.State.Terminated != nil && c.State.Terminated.Reason != "":
				reason = c.State.Terminated.Reason
			case c.State.Terminated != nil:
				if c.State.Terminated.Signal != 0 {
					reason = fmt.Sprintf("Signal:%d", c.State.Terminated.Signal)
				} else {
					reason = fmt.Sprintf("ExitCode:%d", c.State.Terminated.ExitCode)
				}
			case c.State.Running != nil && c.Ready:
				hasRunning = true
			}
		}
		if reason == "Completed" && hasRunning {
			reason = "Running"
		}
	}
	if p.Metadata.DeletionTimestamp != "" {
		if p.Status.Reason == "NodeLost" {
			reason = "Unknown"
		} else {
			reason = "Terminating"
		}
	}
	return reason
}

func ParsePods(b []byte) ([]PodItem, error) {
	rs, err := decodeEach[rawPod](b)
	if err != nil {
		return nil, err
	}
	out := make([]PodItem, 0, len(rs))
	for _, r := range rs {
		ready, restarts := 0, 0
		for _, c := range r.Status.ContainerStatuses {
			if c.Ready {
				ready++
			}
			restarts += c.RestartCount
		}
		names := make([]string, 0, len(r.Spec.Containers))
		for _, c := range r.Spec.Containers {
			names = append(names, c.Name)
		}
		out = append(out, PodItem{
			Namespace: r.Metadata.Namespace, Name: r.Metadata.Name,
			Ready:  fmt.Sprintf("%d/%d", ready, len(r.Spec.Containers)),
			Status: podStatus(r), Restarts: restarts, Node: r.Spec.NodeName, PodIP: r.Status.PodIP,
			Containers: names, CreatedAt: r.Metadata.created(),
		})
	}
	return out, nil
}

// ---------------------------------------------------------------- network

func ParseServices(b []byte) ([]ServiceItem, error) {
	type raw struct {
		Metadata rawMeta `json:"metadata"`
		Spec     struct {
			Type        string   `json:"type"`
			ClusterIP   string   `json:"clusterIP"`
			ExternalIPs []string `json:"externalIPs"`
			Ports       []struct {
				Port     int    `json:"port"`
				NodePort int    `json:"nodePort"`
				Protocol string `json:"protocol"`
			} `json:"ports"`
		} `json:"spec"`
		Status struct {
			LoadBalancer struct {
				Ingress []struct {
					IP       string `json:"ip"`
					Hostname string `json:"hostname"`
				} `json:"ingress"`
			} `json:"loadBalancer"`
		} `json:"status"`
	}
	rs, err := decodeEach[raw](b)
	if err != nil {
		return nil, err
	}
	out := make([]ServiceItem, 0, len(rs))
	for _, r := range rs {
		var ports, ext []string
		for _, p := range r.Spec.Ports {
			proto := p.Protocol
			if proto == "" {
				proto = "TCP"
			}
			if p.NodePort > 0 {
				ports = append(ports, fmt.Sprintf("%d:%d/%s", p.Port, p.NodePort, proto))
			} else {
				ports = append(ports, fmt.Sprintf("%d/%s", p.Port, proto))
			}
		}
		ext = append(ext, r.Spec.ExternalIPs...)
		for _, in := range r.Status.LoadBalancer.Ingress {
			if in.IP != "" {
				ext = append(ext, in.IP)
			} else if in.Hostname != "" {
				ext = append(ext, in.Hostname)
			}
		}
		ex := strings.Join(ext, ",")
		if ex == "" {
			ex = "<none>"
		}
		typ := r.Spec.Type
		if typ == "" {
			typ = "ClusterIP"
		}
		out = append(out, ServiceItem{
			Namespace: r.Metadata.Namespace, Name: r.Metadata.Name, Type: typ, ClusterIP: r.Spec.ClusterIP,
			ExternalIP: ex, Ports: strings.Join(ports, ","), CreatedAt: r.Metadata.created(),
		})
	}
	return out, nil
}

func ParseIngresses(b []byte) ([]IngressItem, error) {
	type raw struct {
		Metadata rawMeta `json:"metadata"`
		Spec     struct {
			IngressClassName string     `json:"ingressClassName"`
			TLS              []struct{} `json:"tls"`
			Rules            []struct {
				Host string `json:"host"`
				HTTP *struct {
					Paths []struct {
						Path    string `json:"path"`
						Backend struct {
							Service *struct {
								Name string `json:"name"`
								Port struct {
									Number int    `json:"number"`
									Name   string `json:"name"`
								} `json:"port"`
							} `json:"service"`
						} `json:"backend"`
					} `json:"paths"`
				} `json:"http"`
			} `json:"rules"`
		} `json:"spec"`
		Status struct {
			LoadBalancer struct {
				Ingress []struct {
					IP       string `json:"ip"`
					Hostname string `json:"hostname"`
				} `json:"ingress"`
			} `json:"loadBalancer"`
		} `json:"status"`
	}
	rs, err := decodeEach[raw](b)
	if err != nil {
		return nil, err
	}
	out := make([]IngressItem, 0, len(rs))
	for _, r := range rs {
		it := IngressItem{
			Namespace: r.Metadata.Namespace, Name: r.Metadata.Name, Class: r.Spec.IngressClassName,
			Hosts: []string{}, Paths: []string{}, TLS: len(r.Spec.TLS) > 0, CreatedAt: r.Metadata.created(),
		}
		if it.Class == "" {
			it.Class = r.Metadata.Annotations["kubernetes.io/ingress.class"]
		}
		seen := map[string]bool{}
		for _, rule := range r.Spec.Rules {
			if rule.Host != "" && !seen[rule.Host] {
				seen[rule.Host] = true
				it.Hosts = append(it.Hosts, rule.Host)
			}
			if rule.HTTP == nil {
				continue
			}
			for _, p := range rule.HTTP.Paths {
				path := p.Path
				if path == "" {
					path = "/"
				}
				target := ""
				if s := p.Backend.Service; s != nil {
					if s.Port.Number > 0 {
						target = fmt.Sprintf("%s:%d", s.Name, s.Port.Number)
					} else {
						target = fmt.Sprintf("%s:%s", s.Name, s.Port.Name)
					}
				}
				it.Paths = append(it.Paths, path+" → "+target)
			}
		}
		var addrs []string
		for _, in := range r.Status.LoadBalancer.Ingress {
			if in.IP != "" {
				addrs = append(addrs, in.IP)
			} else if in.Hostname != "" {
				addrs = append(addrs, in.Hostname)
			}
		}
		it.Address = strings.Join(addrs, ",")
		out = append(out, it)
	}
	return out, nil
}
