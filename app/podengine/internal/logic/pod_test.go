package logic

import (
	"testing"

	"zero-service/app/podengine/podengine"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
)

func TestPodPhaseFromSummary(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		state  container.ContainerState
		status string
		want   podengine.PodPhasePb
	}{
		{"running", "running", "Up 2 hours", podengine.PodPhasePb_POD_PHASE_RUNNING},
		{"paused", "paused", "Up 2 hours (Paused)", podengine.PodPhasePb_POD_PHASE_PAUSED},
		{"created", "created", "Created", podengine.PodPhasePb_POD_PHASE_PENDING},
		{"restarting", "restarting", "Restarting (1) 2 seconds ago", podengine.PodPhasePb_POD_PHASE_PENDING},
		{"exited zero", "exited", "Exited (0) 2 minutes ago", podengine.PodPhasePb_POD_PHASE_STOPPED},
		{"exited sigkill", "exited", "Exited (137) 2 minutes ago", podengine.PodPhasePb_POD_PHASE_STOPPED},
		{"exited sigterm", "exited", "Exited (143) 2 minutes ago", podengine.PodPhasePb_POD_PHASE_STOPPED},
		{"exited failed", "exited", "Exited (2) 2 minutes ago", podengine.PodPhasePb_POD_PHASE_FAILED},
		{"exited without code", "exited", "Exited", podengine.PodPhasePb_POD_PHASE_STOPPED},
		{"dead", "dead", "Dead", podengine.PodPhasePb_POD_PHASE_FAILED},
		{"removing", "removing", "Removal In Progress", podengine.PodPhasePb_POD_PHASE_UNKNOWN},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := podPhaseFromSummary(tt.state, tt.status); got != tt.want {
				t.Fatalf("podPhaseFromSummary() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPodPhaseFromInspectState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		state *container.State
		want  podengine.PodPhasePb
	}{
		{"nil", nil, podengine.PodPhasePb_POD_PHASE_UNKNOWN},
		{"running", &container.State{Running: true, Status: "running"}, podengine.PodPhasePb_POD_PHASE_RUNNING},
		{"paused", &container.State{Paused: true, Status: "paused"}, podengine.PodPhasePb_POD_PHASE_PAUSED},
		{"restarting", &container.State{Restarting: true, Status: "restarting"}, podengine.PodPhasePb_POD_PHASE_PENDING},
		{"created", &container.State{Status: "created"}, podengine.PodPhasePb_POD_PHASE_PENDING},
		{"exited zero", &container.State{Status: "exited", ExitCode: 0}, podengine.PodPhasePb_POD_PHASE_STOPPED},
		{"exited failed", &container.State{Status: "exited", ExitCode: 2}, podengine.PodPhasePb_POD_PHASE_FAILED},
		{"exited sigkill", &container.State{Status: "exited", ExitCode: 137}, podengine.PodPhasePb_POD_PHASE_STOPPED},
		{"exited sigterm", &container.State{Status: "exited", ExitCode: 143}, podengine.PodPhasePb_POD_PHASE_STOPPED},
		{"dead", &container.State{Dead: true, Status: "dead"}, podengine.PodPhasePb_POD_PHASE_FAILED},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := podPhaseFromInspectState(tt.state); got != tt.want {
				t.Fatalf("podPhaseFromInspectState() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseExitCodeFromStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status string
		want   int32
		ok     bool
	}{
		{"Exited (0) 2 minutes ago", 0, true},
		{"Exited (137) 2 minutes ago", 137, true},
		{"Exited (256) 2 minutes ago", 0, false},
		{"Exited (-1) 2 minutes ago", 0, false},
		{"Up 2 hours", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseExitCodeFromStatus(tt.status)
		if got != tt.want || ok != tt.ok {
			t.Fatalf("parseExitCodeFromStatus(%q) = %d, %v; want %d, %v", tt.status, got, ok, tt.want, tt.ok)
		}
	}
}

func TestMaskSensitiveEnv(t *testing.T) {
	t.Parallel()

	env := map[string]string{
		"PATH":                   "/usr/bin",
		"DB_PASSWORD":            "secret",
		"GITHUB_TOKEN":           "token",
		"TOKENIZERS_PARALLELISM": "false",
		"MYSQL_PWD":              "pwd",
		"API_KEY":                "key",
		"PWD":                    "/app",
		"PGPASSWORD":             "pgpwd",
	}
	masked := maskSensitiveEnv(env)
	for key, want := range map[string]string{
		"PATH":                   "/usr/bin",
		"DB_PASSWORD":            maskedEnvValue,
		"GITHUB_TOKEN":           maskedEnvValue,
		"TOKENIZERS_PARALLELISM": "false",
		"MYSQL_PWD":              maskedEnvValue,
		"API_KEY":                maskedEnvValue,
		"PWD":                    "/app",
		"PGPASSWORD":             maskedEnvValue,
	} {
		if masked[key] != want {
			t.Fatalf("maskSensitiveEnv()[%q] = %q, want %q", key, masked[key], want)
		}
	}
	if env["DB_PASSWORD"] != "secret" {
		t.Fatal("maskSensitiveEnv mutated the input map")
	}
}

func TestBuildPortBindings(t *testing.T) {
	t.Parallel()

	got := buildPortBindings([]*podengine.PortBindingPb{
		{HostPort: 8080, ContainerPort: 80, Protocol: "tcp"},
		{ContainerPort: 443},
	})
	if binding := got[nat.Port("80/tcp")]; len(binding) != 1 || binding[0].HostIP != "0.0.0.0" || binding[0].HostPort != "8080" {
		t.Fatalf("unexpected 80/tcp binding: %v", binding)
	}
	if binding := got[nat.Port("443/tcp")]; len(binding) != 1 || binding[0].HostPort != "" {
		t.Fatalf("unexpected 443/tcp binding: %v", binding)
	}
}

func TestPortBindingsRejectsInvalidHostPort(t *testing.T) {
	t.Parallel()

	settings := &container.NetworkSettings{
		Ports: nat.PortMap{
			nat.Port("80/tcp"): {{HostIP: "0.0.0.0", HostPort: "70000"}},
			nat.Port("81/tcp"): {{HostIP: "0.0.0.0", HostPort: "-1"}},
			nat.Port("82/tcp"): {{HostIP: "0.0.0.0", HostPort: "65535"}},
		},
	}
	items := portBindingsFromPortMap(settings.Ports)
	if len(items) != 3 {
		t.Fatalf("len(items) = %d, want 3", len(items))
	}
	byPort := make(map[uint32]uint32, len(items))
	for _, item := range items {
		byPort[item.ContainerPort] = item.HostPort
	}
	if byPort[80] != 0 || byPort[81] != 0 {
		t.Fatalf("invalid host port should become 0: %v", byPort)
	}
	if byPort[82] != 65535 {
		t.Fatalf("valid host port = %d, want 65535", byPort[82])
	}
}

func TestPortBindingsFromNetwork(t *testing.T) {
	t.Parallel()

	settings := &container.NetworkSettings{
		Ports: nat.PortMap{
			nat.Port("80/tcp"): {{HostIP: "0.0.0.0", HostPort: "8080"}},
			nat.Port("53/udp"): nil,
		},
	}
	items := portBindingsFromPortMap(settings.Ports)
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if items[0].ContainerPort != 53 || items[0].HostPort != 0 {
		t.Fatalf("unexpected first item: %v", items[0])
	}
	if items[1].ContainerPort != 80 || items[1].HostPort != 8080 {
		t.Fatalf("unexpected second item: %v", items[1])
	}
}

func TestNetworkEndpointAddress(t *testing.T) {
	t.Parallel()

	networks := map[string]*network.EndpointSettings{
		"bridge":  {IPAddress: "172.17.0.2", Gateway: "172.17.0.1"},
		"backend": {IPAddress: "172.18.0.3", Gateway: "172.18.0.1"},
	}
	ip, gateway := networkEndpointAddress("backend", networks)
	if ip != "172.18.0.3" || gateway != "172.18.0.1" {
		t.Fatalf("networkEndpointAddress() = %q, %q", ip, gateway)
	}
	ip, gateway = networkEndpointAddress("missing", networks)
	if ip != "172.18.0.3" || gateway != "172.18.0.1" {
		t.Fatalf("networkEndpointAddress(fallback) = %q, %q", ip, gateway)
	}
}

func TestPageItems(t *testing.T) {
	t.Parallel()

	items := []int{1, 2, 3, 4, 5}
	if got := pageItems(items, 2, 1); len(got) != 2 || got[0] != 1 {
		t.Fatalf("pageItems(first page) = %v", got)
	}
	if got := pageItems(items, 2, 3); len(got) != 1 || got[0] != 5 {
		t.Fatalf("pageItems(last page) = %v", got)
	}
	if got := pageItems(items, 2, 6); len(got) != 0 {
		t.Fatalf("pageItems(out of range) = %v", got)
	}

	pageSize, pageNum := normalizePage(0, 0, 100)
	if pageSize != 100 || pageNum != 1 {
		t.Fatalf("normalizePage() = %d, %d", pageSize, pageNum)
	}
}

func TestPortBindingsFromSummary(t *testing.T) {
	t.Parallel()

	items := portBindingsFromSummary([]container.Port{
		{IP: "0.0.0.0", PublicPort: 8000, PrivatePort: 8000, Type: "tcp"},
		{IP: "::", PublicPort: 8000, PrivatePort: 8000, Type: "tcp"},
		{PrivatePort: 80, Type: "tcp"},
	})
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if items[0].ContainerPort != 80 || items[0].HostPort != 0 {
		t.Fatalf("unexpected unpublished port: %+v", items[0])
	}
	if items[1].HostIp != "0.0.0.0" || items[1].HostPort != 8000 {
		t.Fatalf("unexpected published port: %+v", items[1])
	}
}

func TestContainerFinishedTime(t *testing.T) {
	t.Parallel()

	if got := containerFinishedTime(nil); got != "" {
		t.Fatalf("containerFinishedTime(nil) = %q", got)
	}
	running := &container.State{Status: "running", FinishedAt: "2026-11-30T05:25:40.000000000Z"}
	if got := containerFinishedTime(running); got != "" {
		t.Fatalf("containerFinishedTime(running) = %q, want empty", got)
	}
	exited := &container.State{Status: "exited", FinishedAt: "2026-11-30T05:25:40.000000000Z"}
	if got := containerFinishedTime(exited); got == "" {
		t.Fatal("containerFinishedTime(exited) should not be empty")
	}
}
