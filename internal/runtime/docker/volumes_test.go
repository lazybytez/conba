package docker_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/runtime/docker"
)

const containerWithVolumes = `[{"Id":"1","Names":["/app"],"Mounts":[
	{"Type":"volume","Name":"plain","Source":"/v/plain","Destination":"/a"},
	{"Type":"volume","Name":"disk","Source":"/v/disk","Destination":"/b"},
	{"Type":"volume","Name":"nfs","Source":"/v/nfs","Destination":"/c"},
	{"Type":"volume","Name":"plugin","Source":"/v/plugin","Destination":"/d"},
	{"Type":"bind","Source":"/srv","Destination":"/e"}]}]`

const volumeList = `{"Volumes":[
	{"Name":"plain","Driver":"local","Options":null},
	{"Name":"disk","Driver":"local","Options":{"type":"ext4","device":"/dev/sdb1"}},
	{"Name":"nfs","Driver":"local","Options":{"type":"nfs4","o":"addr=192.0.2.1","device":":/x"}},
	{"Name":"plugin","Driver":"example/s3fs:latest","Options":{}}]}`

func listDaemon(t *testing.T, containers, volumes string, volumeStatus int) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Api-Version", "1.47")
			writer.Header().Set("Content-Type", "application/json")

			switch {
			case strings.HasSuffix(request.URL.Path, "/containers/json"):
				_, _ = writer.Write([]byte(containers))
			case strings.HasSuffix(request.URL.Path, "/volumes"):
				writer.WriteHeader(volumeStatus)
				_, _ = writer.Write([]byte(volumes))
			}
		}))
	t.Cleanup(server.Close)

	return "tcp://" + strings.TrimPrefix(server.URL, "http://")
}

func TestListContainers_FindsNetworkVolumes(t *testing.T) {
	t.Parallel()

	client, err := docker.New(t.Context(),
		listDaemon(t, containerWithVolumes, volumeList, http.StatusOK))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	containers, err := client.ListContainers(t.Context())
	if err != nil || len(containers) != 1 {
		t.Fatalf("ListContainers() = %v, %v, want one container", containers, err)
	}

	want := map[string]string{
		"plain": "", "disk": "", "nfs": "nfs4", "plugin": "example/s3fs:latest", "/srv": "",
	}
	for _, mount := range containers[0].Mounts {
		if mount.Network != want[mount.Name] {
			t.Errorf("%s: Network = %q, want %q", mount.Name, mount.Network, want[mount.Name])
		}
	}
}

func TestListContainers_VolumeListFails(t *testing.T) {
	t.Parallel()

	const bindOnly = `[{"Id":"1","Names":["/app"],"Mounts":[
		{"Type":"bind","Source":"/srv","Destination":"/e"}]}]`

	for containers, wantErr := range map[string]bool{containerWithVolumes: true, bindOnly: false} {
		client, err := docker.New(t.Context(),
			listDaemon(t, containers, `{"message":"forbidden"}`, http.StatusForbidden))
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		_, err = client.ListContainers(t.Context())
		if (err != nil) != wantErr {
			t.Errorf("ListContainers() error = %v, want an error: %v", err, wantErr)
		}
	}
}
