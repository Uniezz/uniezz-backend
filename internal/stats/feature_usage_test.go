package stats

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func screenUse(device, screen, version, days, seconds string) []json.RawMessage {
	return []json.RawMessage{
		json.RawMessage(`"` + device + `"`), json.RawMessage(`"` + screen + `"`), json.RawMessage(`"` + version + `"`),
		json.RawMessage(days), json.RawMessage(seconds),
	}
}

func TestFeatureUsage(t *testing.T) {
	m := New(fakeProfiles{}, fakeLog{rows: [][]json.RawMessage{
		screenUse("a", "/(tabs)/feed", "3.0.0", `["2026-12-10"]`, "40"),
		screenUse("a", "/post/[id]", "4.0.0", `["2026-12-25"]`, "20"),
		screenUse("a", "/(tabs)/meet/map", "4.0.0", `["2026-12-25"]`, "5"),
		screenUse("b", "/(tabs)/feed", "3.0.0", `["2026-12-11"]`, "10"),
		screenUse("c", "/onboarding", "4.0.0", `["2026-12-24"]`, "90"),
		screenUse("d", "/brand-new", "4.0.0", `["2026-12-26"]`, "1"),
	}}, fakeStores{}, "test")

	usage, err := m.featureUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	day := func(s string) *string { return &s }
	for _, tc := range []struct {
		name string
		want FeatureUsage
	}{
		{"screens of one feature count together", FeatureUsage{Feature: "feed", Active: 3, Opened: 2, CouldReturn: 1, Returned: 1, MedianSeconds: 60, Since: day("2026-12-10")}},
		{"devices on versions without the feature are left out", FeatureUsage{Feature: "map", Active: 2, Opened: 1, CouldReturn: 1, MedianSeconds: 5, Since: day("2026-12-24")}},
		{"an unknown screen is a feature of its own", FeatureUsage{Feature: "/brand-new", Active: 2, Opened: 1, MedianSeconds: 1, Since: day("2026-12-24")}},
		{"a feature nobody opened is still listed", FeatureUsage{Feature: "rewards"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i := slices.IndexFunc(usage, func(u FeatureUsage) bool { return u.Feature == tc.want.Feature })
			if i < 0 {
				t.Fatalf("%s is missing from %+v", tc.want.Feature, usage)
			}
			got, _ := json.Marshal(usage[i])
			want, _ := json.Marshal(tc.want)
			if string(got) != string(want) {
				t.Errorf("got %s, want %s", got, want)
			}
		})
	}
	if slices.ContainsFunc(usage, func(u FeatureUsage) bool { return u.Feature == "/onboarding" }) {
		t.Error("onboarding is listed, want it left out")
	}

	m.requests = fakeLog{err: errors.New("down")}
	if _, err := m.featureUsage(context.Background()); !errors.Is(err, ErrActivityUnavailable) {
		t.Errorf("err = %v, want ErrActivityUnavailable", err)
	}
}
