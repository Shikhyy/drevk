package graph

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Shikhyy/drevk/internal/canonical"
)

// ComposeCollectorVersion identifies this parser in all edges it produces.
const ComposeCollectorVersion = "compose-parser/0.1.0"

type composeService struct {
	Image       string   `yaml:"image"`
	Build       any      `yaml:"build"`
	DependsOn   any      `yaml:"depends_on"`
	Networks    any      `yaml:"networks"`
	NetworkMode string   `yaml:"network_mode"`
	Ports       []any    `yaml:"ports"`
	Privileged  bool     `yaml:"privileged"`
	Pid         string   `yaml:"pid"`
	User        string   `yaml:"user"`
	Volumes     []string `yaml:"volumes"`
	Environment any      `yaml:"environment"`
}

type composeDocument struct {
	Services map[string]composeService `yaml:"services"`
	Networks map[string]any            `yaml:"networks"`
}

// ParseCompose parses a Docker Compose document into a declared dependency
// graph. Network-sharing relationships are marked inferred and low confidence;
// they are never presented as observed traffic.
func ParseCompose(data []byte, sourceRef, collectedAt string) (*Graph, error) {
	var doc composeDocument
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse compose: %w", err)
	}
	if len(doc.Services) == 0 {
		return nil, fmt.Errorf("compose document has no services")
	}
	hash := canonical.SHA256Hex(data)
	evidenceID := "ev-compose-" + hash[:12]
	g := &Graph{
		SchemaVersion: "drevk.graph.v1",
		Sources: []SourceSummary{{
			SourceRef:   sourceRef,
			Kind:        "docker_compose",
			SHA256:      hash,
			Collector:   ComposeCollectorVersion,
			CollectedAt: collectedAt,
		}},
	}

	serviceNames := make([]string, 0, len(doc.Services))
	for name := range doc.Services {
		serviceNames = append(serviceNames, name)
	}
	sort.Strings(serviceNames)

	nodes := map[string]*Node{}
	addService := func(name string, attrs map[string]any) {
		id := "svc-" + name
		if _, ok := nodes[id]; ok {
			return
		}
		nodes[id] = &Node{
			ID:           id,
			Type:         NodeService,
			Name:         name,
			Status:       StatusDeclared,
			Attributes:   attrs,
			EvidenceRefs: []string{evidenceID},
			SourceRefs:   []string{sourceRef},
		}
	}

	networkUse := map[string]map[string]bool{}
	for _, name := range serviceNames {
		svc := doc.Services[name]
		attrs := map[string]any{}
		if svc.Image != "" {
			attrs["image"] = svc.Image
		}
		if svc.Build != nil {
			attrs["build"] = true
		}
		if svc.NetworkMode != "" {
			attrs["network_mode"] = svc.NetworkMode
			if svc.NetworkMode == "host" {
				g.Warnings = append(g.Warnings, fmt.Sprintf("service %q uses network_mode=host; DREVK sandbox policy requires isolated networks", name))
			}
		}
		if svc.Privileged {
			attrs["privileged"] = true
			g.Warnings = append(g.Warnings, fmt.Sprintf("service %q requests privileged mode", name))
		}
		if svc.Pid != "" {
			attrs["pid"] = svc.Pid
			if svc.Pid == "host" {
				g.Warnings = append(g.Warnings, fmt.Sprintf("service %q shares the host PID namespace", name))
			}
		}
		if svc.User != "" {
			attrs["user"] = svc.User
		}
		if len(svc.Ports) > 0 {
			ports := make([]string, 0, len(svc.Ports))
			for _, p := range svc.Ports {
				ports = append(ports, fmt.Sprint(p))
			}
			attrs["ports"] = ports
		}
		for _, v := range svc.Volumes {
			if strings.Contains(v, "/var/run/docker.sock") {
				g.Warnings = append(g.Warnings, fmt.Sprintf("service %q mounts the host Docker socket", name))
			}
		}
		addService(name, attrs)
		for _, dep := range dependsOnList(svc.DependsOn) {
			addService(dep, map[string]any{"external_to_compose": true})
			edgeID := fmt.Sprintf("edge-%s-depends_on-%s", name, dep)
			g.Edges = append(g.Edges, Edge{
				EdgeID:       edgeID,
				Source:       "svc-" + name,
				Relationship: RelDependsOn,
				Target:       "svc-" + dep,
				Status:       StatusDeclared,
				EvidenceRefs: []string{evidenceID},
				SourceRefs:   []string{sourceRef},
				Collector:    ComposeCollectorVersion,
				CollectedAt:  collectedAt,
				Confidence:   "high",
			})
		}
		nets := networkList(svc.Networks)
		for _, net := range nets {
			if networkUse[net] == nil {
				networkUse[net] = map[string]bool{}
			}
			networkUse[net][name] = true
		}
	}

	// Network nodes are declared.
	for net := range networkUse {
		id := "net-" + net
		_, defined := doc.Networks[net]
		nodes[id] = &Node{
			ID:           id,
			Type:         NodeNetworkEndpoint,
			Name:         net,
			Status:       StatusDeclared,
			Attributes:   map[string]any{"declared_in_compose": defined},
			EvidenceRefs: []string{evidenceID},
			SourceRefs:   []string{sourceRef},
		}
	}

	// Services sharing a network may communicate. This is an inferred
	// relationship, not observed traffic.
	netNames := make([]string, 0, len(networkUse))
	for net := range networkUse {
		netNames = append(netNames, net)
	}
	sort.Strings(netNames)
	for _, net := range netNames {
		names := make([]string, 0, len(networkUse[net]))
		for name := range networkUse[net] {
			names = append(names, name)
		}
		sort.Strings(names)
		for i := 0; i < len(names); i++ {
			for j := i + 1; j < len(names); j++ {
				a, b := names[i], names[j]
				edgeID := fmt.Sprintf("edge-inferred-%s-communicates_with-%s", a, b)
				g.Edges = append(g.Edges, Edge{
					EdgeID:       edgeID,
					Source:       "svc-" + a,
					Relationship: RelCommunicatesWith,
					Target:       "svc-" + b,
					Status:       StatusInferred,
					EvidenceRefs: []string{evidenceID},
					SourceRefs:   []string{sourceRef},
					Collector:    ComposeCollectorVersion,
					CollectedAt:  collectedAt,
					Confidence:   "low",
					Inferred:     true,
				})
			}
		}
	}

	g.Nodes = make([]Node, 0, len(nodes))
	for _, n := range nodes {
		g.Nodes = append(g.Nodes, *n)
	}
	g.Sort()
	if err := g.Validate(); err != nil {
		return nil, fmt.Errorf("compose graph invalid: %w", err)
	}
	return g, nil
}

func dependsOnList(v any) []string {
	var out []string
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		for _, item := range t {
			switch x := item.(type) {
			case string:
				out = append(out, x)
			case map[string]any:
				for k := range x {
					out = append(out, k)
				}
			}
		}
	case map[string]any:
		for k := range t {
			out = append(out, k)
		}
	case []string:
		out = append(out, t...)
	case string:
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func networkList(v any) []string {
	var out []string
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
	case map[string]any:
		for k := range t {
			out = append(out, k)
		}
	case []string:
		out = append(out, t...)
	case string:
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}
