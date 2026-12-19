package simulator

import (
	"context"
	"fmt"

	"github.com/Shikhyy/drevk/internal/mcp"
)

// Lab supplies the restricted MCP gateway and its execution state for a run.
// The embedded lab runs in-process for deterministic tests and offline use;
// the Docker lab talks to the local Compose gateway over HTTP.
type Lab interface {
	Name() string
	Gateway() mcp.Gateway
}

// EmbeddedLab is the deterministic in-process lab. It uses the embedded
// restricted gateway with synthetic fixture tickets only.
type EmbeddedLab struct {
	gw *mcp.EmbeddedGateway
}

// NewEmbeddedLab returns a fresh embedded lab with empty state.
func NewEmbeddedLab() *EmbeddedLab {
	return &EmbeddedLab{gw: mcp.NewEmbeddedGateway(nil)}
}

// Name implements Lab.
func (l *EmbeddedLab) Name() string { return "embedded-deterministic" }

// Gateway implements Lab.
func (l *EmbeddedLab) Gateway() mcp.Gateway { return l.gw }

// DockerLab talks to a gateway running in the local Docker Compose lab. The
// endpoint must be a loopback/local Compose address explicitly configured by
// the operator; the runner never discovers or contacts external endpoints.
type DockerLab struct {
	gw *mcp.HTTPGateway
}

// NewDockerLab wraps an HTTP gateway client in a Lab.
func NewDockerLab(gw *mcp.HTTPGateway) *DockerLab {
	return &DockerLab{gw: gw}
}

// Name implements Lab.
func (l *DockerLab) Name() string { return "docker-compose" }

// Gateway implements Lab.
func (l *DockerLab) Gateway() mcp.Gateway {
	if l.gw == nil {
		return nil
	}
	return l.gw
}

// Health verifies the local Docker gateway is reachable before a run starts.
func (l *DockerLab) Health(ctx context.Context) error {
	if l.gw == nil {
		return fmt.Errorf("docker lab requires a configured gateway URL")
	}
	return l.gw.Health(ctx)
}
