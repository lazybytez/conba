package filter_test

import (
	"testing"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/filter"
	"github.com/lazybytez/conba/internal/runtime"
)

func emptyConfig() config.DiscoveryConfig {
	return config.DiscoveryConfig{
		OptInOnly: false,
		Include:   config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
		Exclude:   config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
	}
}

func makeTarget(
	containerID, name string,
	labels map[string]string,
	mountName, mountDest string,
) discovery.Target {
	return discovery.Target{
		Container: runtime.ContainerInfo{
			ID:     containerID,
			Name:   name,
			Labels: labels,
			Mounts: nil,
		},
		Mount: runtime.MountInfo{
			Type:        "volume",
			Name:        mountName,
			Source:      "",
			Destination: mountDest,
			ReadOnly:    false,
			Network:     "",
		},
	}
}

func TestApply_DefaultInclude(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeTarget("c1", "app", map[string]string{}, "data", "/data"),
		makeTarget("c1", "app", map[string]string{}, "logs", "/logs"),
	}

	result := filter.Apply(targets, emptyConfig())

	if len(result.Included) != 2 {
		t.Errorf("want 2 included, got %d", len(result.Included))
	}

	if len(result.Excluded) != 0 {
		t.Errorf("want 0 excluded, got %d", len(result.Excluded))
	}
}

func TestApply_DisabledByLabel(t *testing.T) {
	t.Parallel()

	labels := map[string]string{filter.LabelEnabled: filter.LabelValueFalse}
	targets := []discovery.Target{
		makeTarget("c1", "app", labels, "data", "/data"),
		makeTarget("c1", "app", labels, "logs", "/logs"),
	}

	result := filter.Apply(targets, emptyConfig())

	if len(result.Included) != 0 {
		t.Errorf("want 0 included, got %d", len(result.Included))
	}

	if len(result.Excluded) != 2 {
		t.Fatalf("want 2 excluded, got %d", len(result.Excluded))
	}

	for _, exclusion := range result.Excluded {
		if exclusion.Reason != "excluded by conba.enabled=false label" {
			t.Errorf(
				"want reason 'excluded by conba.enabled=false label', got %q",
				exclusion.Reason,
			)
		}
	}
}

func TestApply_ExcludeListBeatsEnabledLabel(t *testing.T) {
	t.Parallel()

	labels := map[string]string{filter.LabelEnabled: filter.LabelValueTrue}
	target := makeTarget("abc123", "app", labels, "data", "/data")

	lists := map[string]config.FilterList{
		"app":  {Names: []string{"app"}, NamePatterns: nil, IDs: nil, IDPatterns: nil},
		"^ap":  {Names: nil, NamePatterns: []string{"^ap"}, IDs: nil, IDPatterns: nil},
		"^abc": {Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: []string{"^abc"}},
	}

	for value, list := range lists {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			cfg := emptyConfig()
			cfg.Exclude = list

			result := filter.Apply([]discovery.Target{target}, cfg)
			if len(result.Excluded) != 1 {
				t.Fatalf("want 1 excluded, got %d", len(result.Excluded))
			}

			want := "matched exclude list: " + value
			if result.Excluded[0].Reason != want {
				t.Errorf("reason = %q, want %q", result.Excluded[0].Reason, want)
			}
		})
	}
}

func TestApply_EnabledLabelBeatsIncludeList(t *testing.T) {
	t.Parallel()

	labels := map[string]string{filter.LabelEnabled: filter.LabelValueTrue}
	target := makeTarget("abc123", "app", labels, "data", "/data")

	cfg := emptyConfig()
	cfg.Include.Names = []string{"other"}
	cfg.OptInOnly = true

	result := filter.Apply([]discovery.Target{target}, cfg)
	if len(result.Included) != 1 {
		t.Errorf("want 1 included, got %d", len(result.Included))
	}
}

func TestApply_ExcludeVolumesLabel(t *testing.T) {
	t.Parallel()

	labels := map[string]string{filter.LabelExcludeVolumes: "logs, temp"}
	targets := []discovery.Target{
		makeTarget("c1", "app", labels, "data", "/data"),
		makeTarget("c1", "app", labels, "logs", "/logs"),
	}

	result := filter.Apply(targets, emptyConfig())

	if len(result.Included) != 1 {
		t.Fatalf("want 1 included, got %d", len(result.Included))
	}

	if len(result.Excluded) != 1 {
		t.Fatalf("want 1 excluded, got %d", len(result.Excluded))
	}

	if result.Excluded[0].Reason != "excluded by conba.exclude-volumes label" {
		t.Errorf(
			"want reason 'excluded by conba.exclude-volumes label', got %q",
			result.Excluded[0].Reason,
		)
	}

	if result.Excluded[0].Target.Mount.Name != "logs" {
		t.Errorf(
			"want excluded mount 'logs', got %q",
			result.Excluded[0].Target.Mount.Name,
		)
	}
}

func TestApply_IncludeListByName(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeTarget("c1", "app", map[string]string{}, "data", "/data"),
		makeTarget("c2", "db", map[string]string{}, "pgdata", "/var/lib/pg"),
	}

	cfg := config.DiscoveryConfig{
		OptInOnly: false,
		Include: config.FilterList{
			Names: []string{"app"}, NamePatterns: nil, IDs: nil, IDPatterns: nil,
		},
		Exclude: config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
	}

	result := filter.Apply(targets, cfg)

	if len(result.Included) != 1 {
		t.Fatalf("want 1 included, got %d", len(result.Included))
	}

	if result.Included[0].Container.Name != "app" {
		t.Errorf(
			"want included container 'app', got %q",
			result.Included[0].Container.Name,
		)
	}

	if len(result.Excluded) != 1 {
		t.Fatalf("want 1 excluded, got %d", len(result.Excluded))
	}

	if result.Excluded[0].Reason != "not in include list" {
		t.Errorf(
			"want reason 'not in include list', got %q",
			result.Excluded[0].Reason,
		)
	}
}

func TestApply_IncludeListByID(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeTarget("abc123", "app", map[string]string{}, "data", "/data"),
		makeTarget("def456", "db", map[string]string{}, "pgdata", "/var/lib/pg"),
	}

	cfg := config.DiscoveryConfig{
		OptInOnly: false,
		Include: config.FilterList{
			Names: nil, NamePatterns: nil, IDs: []string{"abc123"}, IDPatterns: nil,
		},
		Exclude: config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
	}

	result := filter.Apply(targets, cfg)

	if len(result.Included) != 1 {
		t.Fatalf("want 1 included, got %d", len(result.Included))
	}

	if result.Included[0].Container.ID != "abc123" {
		t.Errorf(
			"want included container ID 'abc123', got %q",
			result.Included[0].Container.ID,
		)
	}

	if len(result.Excluded) != 1 {
		t.Errorf("want 1 excluded, got %d", len(result.Excluded))
	}
}

func TestApply_ExcludeListByName(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeTarget("c1", "app", map[string]string{}, "data", "/data"),
		makeTarget("c2", "db", map[string]string{}, "pgdata", "/var/lib/pg"),
	}

	cfg := config.DiscoveryConfig{
		OptInOnly: false,
		Include:   config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
		Exclude: config.FilterList{
			Names: []string{"db"}, NamePatterns: nil, IDs: nil, IDPatterns: nil,
		},
	}

	result := filter.Apply(targets, cfg)

	if len(result.Included) != 1 {
		t.Fatalf("want 1 included, got %d", len(result.Included))
	}

	if len(result.Excluded) != 1 {
		t.Fatalf("want 1 excluded, got %d", len(result.Excluded))
	}

	if result.Excluded[0].Reason != "matched exclude list: db" {
		t.Errorf(
			"want reason 'matched exclude list: db', got %q",
			result.Excluded[0].Reason,
		)
	}
}

func TestApply_ExcludeListByID(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeTarget("abc123", "app", map[string]string{}, "data", "/data"),
		makeTarget("def456", "db", map[string]string{}, "pgdata", "/var/lib/pg"),
	}

	cfg := config.DiscoveryConfig{
		OptInOnly: false,
		Include:   config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
		Exclude: config.FilterList{
			Names: nil, NamePatterns: nil, IDs: []string{"def456"}, IDPatterns: nil,
		},
	}

	result := filter.Apply(targets, cfg)

	if len(result.Included) != 1 {
		t.Fatalf("want 1 included, got %d", len(result.Included))
	}

	if len(result.Excluded) != 1 {
		t.Fatalf("want 1 excluded, got %d", len(result.Excluded))
	}

	if result.Excluded[0].Reason != "matched exclude list: def456" {
		t.Errorf(
			"want reason 'matched exclude list: def456', got %q",
			result.Excluded[0].Reason,
		)
	}
}

func TestApply_OptInMode(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeTarget(
			"c1", "app",
			map[string]string{filter.LabelEnabled: filter.LabelValueTrue},
			"data", "/data",
		),
		makeTarget("c2", "db", map[string]string{}, "pgdata", "/var/lib/pg"),
	}

	cfg := config.DiscoveryConfig{
		OptInOnly: true,
		Include:   config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
		Exclude:   config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
	}

	result := filter.Apply(targets, cfg)

	if len(result.Included) != 1 {
		t.Fatalf("want 1 included, got %d", len(result.Included))
	}

	if result.Included[0].Container.Name != "app" {
		t.Errorf(
			"want included container 'app', got %q",
			result.Included[0].Container.Name,
		)
	}

	if len(result.Excluded) != 1 {
		t.Fatalf("want 1 excluded, got %d", len(result.Excluded))
	}

	if result.Excluded[0].Reason != "opt-in mode: missing conba.enabled=true label" {
		t.Errorf("want opt-in reason, got %q", result.Excluded[0].Reason)
	}
}

func TestApply_EnabledWithExcludeVolumes(t *testing.T) {
	t.Parallel()

	labels := map[string]string{
		filter.LabelEnabled:        filter.LabelValueTrue,
		filter.LabelExcludeVolumes: "logs",
	}
	targets := []discovery.Target{
		makeTarget("c1", "app", labels, "data", "/data"),
		makeTarget("c1", "app", labels, "logs", "/logs"),
	}

	cfg := config.DiscoveryConfig{
		OptInOnly: true,
		Include:   config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
		Exclude:   config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
	}

	result := filter.Apply(targets, cfg)

	if len(result.Included) != 1 {
		t.Fatalf("want 1 included, got %d", len(result.Included))
	}

	if result.Included[0].Mount.Name != "data" {
		t.Errorf(
			"want included mount 'data', got %q",
			result.Included[0].Mount.Name,
		)
	}

	if len(result.Excluded) != 1 {
		t.Fatalf("want 1 excluded, got %d", len(result.Excluded))
	}

	if result.Excluded[0].Target.Mount.Name != "logs" {
		t.Errorf(
			"want excluded mount 'logs', got %q",
			result.Excluded[0].Target.Mount.Name,
		)
	}
}

func TestApply_EmptyTargets(t *testing.T) {
	t.Parallel()

	result := filter.Apply([]discovery.Target{}, emptyConfig())

	if len(result.Included) != 0 {
		t.Errorf("want 0 included, got %d", len(result.Included))
	}

	if len(result.Excluded) != 0 {
		t.Errorf("want 0 excluded, got %d", len(result.Excluded))
	}
}

func TestApply_IncludeByNamePattern(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeTarget("c1", "app-web", nil, "data", "/data"),
		makeTarget("c2", "db-postgres", nil, "pgdata", "/var/lib/pg"),
		makeTarget("c3", "app-api", nil, "logs", "/logs"),
	}

	cfg := config.DiscoveryConfig{
		OptInOnly: false,
		Include: config.FilterList{
			Names: nil, NamePatterns: []string{"^app-"}, IDs: nil, IDPatterns: nil,
		},
		Exclude: config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
	}

	result := filter.Apply(targets, cfg)

	if len(result.Included) != 2 {
		t.Fatalf("want 2 included, got %d", len(result.Included))
	}

	if len(result.Excluded) != 1 {
		t.Fatalf("want 1 excluded, got %d", len(result.Excluded))
	}
}

func TestApply_ExcludeByNamePattern(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeTarget("c1", "app-web", nil, "data", "/data"),
		makeTarget("c2", "db-postgres", nil, "pgdata", "/var/lib/pg"),
	}

	cfg := config.DiscoveryConfig{
		OptInOnly: false,
		Include:   config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
		Exclude: config.FilterList{
			Names: nil, NamePatterns: []string{"^db-"}, IDs: nil, IDPatterns: nil,
		},
	}

	result := filter.Apply(targets, cfg)

	if len(result.Included) != 1 {
		t.Fatalf("want 1 included, got %d", len(result.Included))
	}

	if len(result.Excluded) != 1 {
		t.Fatalf("want 1 excluded, got %d", len(result.Excluded))
	}
}

func TestApply_IncludeByIDPattern(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeTarget("abc123", "app", nil, "data", "/data"),
		makeTarget("def456", "db", nil, "pgdata", "/var/lib/pg"),
	}

	cfg := config.DiscoveryConfig{
		OptInOnly: false,
		Include: config.FilterList{
			Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: []string{"^abc"},
		},
		Exclude: config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
	}

	result := filter.Apply(targets, cfg)

	if len(result.Included) != 1 {
		t.Fatalf("want 1 included, got %d", len(result.Included))
	}

	if result.Included[0].Container.ID != "abc123" {
		t.Errorf("want abc123, got %s", result.Included[0].Container.ID)
	}
}

func TestApply_ExcludeByIDPattern(t *testing.T) {
	t.Parallel()

	targets := []discovery.Target{
		makeTarget("abc123", "app", nil, "data", "/data"),
		makeTarget("def456", "db", nil, "pgdata", "/var/lib/pg"),
	}

	cfg := config.DiscoveryConfig{
		OptInOnly: false,
		Include:   config.FilterList{Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: nil},
		Exclude: config.FilterList{
			Names: nil, NamePatterns: nil, IDs: nil, IDPatterns: []string{"^def"},
		},
	}

	result := filter.Apply(targets, cfg)

	if len(result.Included) != 1 {
		t.Fatalf("want 1 included, got %d", len(result.Included))
	}

	if len(result.Excluded) != 1 {
		t.Fatalf("want 1 excluded, got %d", len(result.Excluded))
	}
}

type mountSpec struct {
	mountType string
	name      string
	dest      string
}

func makeTargetsWithLabels(
	containerName string,
	labels map[string]string,
	mounts []mountSpec,
) []discovery.Target {
	targets := make([]discovery.Target, 0, len(mounts))

	for _, mount := range mounts {
		targets = append(targets, discovery.Target{
			Container: runtime.ContainerInfo{
				ID:     "c1",
				Name:   containerName,
				Labels: labels,
				Mounts: nil,
			},
			Mount: runtime.MountInfo{
				Type:        mount.mountType,
				Name:        mount.name,
				Source:      "",
				Destination: mount.dest,
				ReadOnly:    false,
				Network:     "",
			},
		})
	}

	return targets
}

func assertExpectation(
	t *testing.T,
	result filter.Result,
	mountDest string,
	excluded bool,
	wantReason string,
) {
	t.Helper()

	if excluded {
		for _, exclusion := range result.Excluded {
			if exclusion.Target.Mount.Destination != mountDest {
				continue
			}

			if exclusion.Reason != wantReason {
				t.Errorf(
					"mount %q: want reason %q, got %q",
					mountDest, wantReason, exclusion.Reason,
				)
			}

			return
		}

		t.Errorf("mount %q: expected to be excluded but was not", mountDest)

		return
	}

	for _, included := range result.Included {
		if included.Mount.Destination == mountDest {
			return
		}
	}

	t.Errorf("mount %q: expected to be included but was not", mountDest)
}

type expectation struct {
	mountDest string
	excluded  bool
	reason    string
}

type bindExclusionCase struct {
	name      string
	container string
	labels    map[string]string
	mounts    []mountSpec
	expect    []expectation
}

const (
	reasonBindToggle = "excluded by conba.exclude-bind-mounts label"
	reasonDestLabel  = "excluded by conba.exclude-mount-destinations label"
)

func runBindExclusionCases(t *testing.T, tests []bindExclusionCase) {
	t.Helper()

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			targets := makeTargetsWithLabels(test.container, test.labels, test.mounts)
			result := filter.Apply(targets, emptyConfig())

			for _, want := range test.expect {
				assertExpectation(t, result, want.mountDest, want.excluded, want.reason)
			}
		})
	}
}

func TestApply_ExcludeBindMountsToggle(t *testing.T) {
	t.Parallel()

	tests := []bindExclusionCase{
		{
			name:      "bind mount with exclude-bind-mounts=true is excluded",
			container: "app",
			labels:    map[string]string{filter.LabelExcludeBindMounts: filter.LabelValueTrue},
			mounts:    []mountSpec{{runtime.MountTypeBind, "/host/path/init.sql", "/init.sql"}},
			expect: []expectation{
				{mountDest: "/init.sql", excluded: true, reason: reasonBindToggle},
			},
		},
		{
			name:      "named volume with exclude-bind-mounts=true is included",
			container: "app",
			labels:    map[string]string{filter.LabelExcludeBindMounts: filter.LabelValueTrue},
			mounts:    []mountSpec{{runtime.MountTypeVolume, "data", "/data"}},
			expect: []expectation{
				{mountDest: "/data", excluded: false, reason: ""},
			},
		},
		{
			name:      "bind mount with exclude-bind-mounts=false is included",
			container: "app",
			labels:    map[string]string{filter.LabelExcludeBindMounts: filter.LabelValueFalse},
			mounts:    []mountSpec{{runtime.MountTypeBind, "/host/path/init.sql", "/init.sql"}},
			expect: []expectation{
				{mountDest: "/init.sql", excluded: false, reason: ""},
			},
		},
		{
			name:      "bind mount with exclude-bind-mounts label absent is included",
			container: "app",
			labels:    map[string]string{},
			mounts:    []mountSpec{{runtime.MountTypeBind, "/host/path/init.sql", "/init.sql"}},
			expect: []expectation{
				{mountDest: "/init.sql", excluded: false, reason: ""},
			},
		},
	}

	runBindExclusionCases(t, tests)
}

func excludeMountDestinationsCases() []bindExclusionCase {
	return []bindExclusionCase{
		{
			name:      "bind mount destination matches label is excluded",
			container: "app",
			labels:    map[string]string{filter.LabelExcludeMountDestinations: "/init.sql"},
			mounts:    []mountSpec{{runtime.MountTypeBind, "/host/path/init.sql", "/init.sql"}},
			expect: []expectation{
				{mountDest: "/init.sql", excluded: true, reason: reasonDestLabel},
			},
		},
		{
			name:      "named volume destination matches label is excluded",
			container: "db",
			labels:    map[string]string{filter.LabelExcludeMountDestinations: "/var/lib/mysql"},
			mounts:    []mountSpec{{runtime.MountTypeVolume, "mysql-data", "/var/lib/mysql"}},
			expect: []expectation{
				{mountDest: "/var/lib/mysql", excluded: true, reason: reasonDestLabel},
			},
		},
		{
			name:      "comma list with whitespace, one entry matches",
			container: "db",
			labels: map[string]string{
				filter.LabelExcludeMountDestinations: " /etc/myapp ,  /var/lib/mysql , /tmp/cache ",
			},
			mounts: []mountSpec{
				{runtime.MountTypeVolume, "mysql-data", "/var/lib/mysql"},
				{runtime.MountTypeVolume, "logs", "/var/log/mysql"},
			},
			expect: []expectation{
				{mountDest: "/var/lib/mysql", excluded: true, reason: reasonDestLabel},
				{mountDest: "/var/log/mysql", excluded: false, reason: ""},
			},
		},
		{
			name:      "no matching entry includes all mounts",
			container: "db",
			labels: map[string]string{
				filter.LabelExcludeMountDestinations: "/etc/myapp,/tmp/cache",
			},
			mounts: []mountSpec{{runtime.MountTypeVolume, "mysql-data", "/var/lib/mysql"}},
			expect: []expectation{
				{mountDest: "/var/lib/mysql", excluded: false, reason: ""},
			},
		},
		{
			name:      "whitespace-only label does not spuriously match",
			container: "db",
			labels:    map[string]string{filter.LabelExcludeMountDestinations: "   ,  ,"},
			mounts: []mountSpec{
				{runtime.MountTypeVolume, "mysql-data", "/var/lib/mysql"},
				{runtime.MountTypeBind, "/host/init.sql", ""},
			},
			expect: []expectation{
				{mountDest: "/var/lib/mysql", excluded: false, reason: ""},
				{mountDest: "", excluded: false, reason: ""},
			},
		},
	}
}

func TestApply_ExcludeMountDestinations(t *testing.T) {
	t.Parallel()

	runBindExclusionCases(t, excludeMountDestinationsCases())
}

func TestApply_ExcludeBindMountsAndDestinationsCombined(t *testing.T) {
	t.Parallel()

	tests := []bindExclusionCase{
		{
			name:      "both labels combined apply union of exclusions",
			container: "db",
			labels: map[string]string{
				filter.LabelExcludeBindMounts:        filter.LabelValueTrue,
				filter.LabelExcludeMountDestinations: "/var/lib/mysql",
			},
			mounts: []mountSpec{
				{runtime.MountTypeBind, "/host/init.sql", "/init.sql"},
				{runtime.MountTypeVolume, "mysql-data", "/var/lib/mysql"},
				{runtime.MountTypeVolume, "logs", "/var/log/mysql"},
			},
			expect: []expectation{
				{mountDest: "/init.sql", excluded: true, reason: reasonBindToggle},
				{mountDest: "/var/lib/mysql", excluded: true, reason: reasonDestLabel},
				{mountDest: "/var/log/mysql", excluded: false, reason: ""},
			},
		},
	}

	runBindExclusionCases(t, tests)
}
