package stats

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// A screen lasts until the next one opens or the app goes to the background, ten minutes at most.
// The app's events carry a device's anonymous id, so people here are devices, not accounts.
const screenUseQuery = `
	SELECT toString(person_id) AS person, screen, version, groupUniqArray(toString(day)) AS days, sum(seconds) AS spent
	FROM (
		SELECT person_id, event, properties.$screen_name AS screen, ifNull(properties.$app_version, '') AS version,
			toDate(toTimeZone(timestamp, 'Europe/Warsaw')) AS day,
			least(600, greatest(0, dateDiff('second', timestamp, leadInFrame(timestamp, 1, timestamp) OVER (
				PARTITION BY person_id ORDER BY timestamp ROWS BETWEEN UNBOUNDED PRECEDING AND UNBOUNDED FOLLOWING)))) AS seconds
		FROM events
		WHERE event IN ('$screen', 'Application Backgrounded') AND properties.$lib = 'posthog-react-native'
			AND timestamp >= toStartOfDay(toTimeZone(now(), 'Europe/Warsaw')) - INTERVAL 29 DAY
	)
	WHERE event = '$screen' AND screen != ''
	GROUP BY person, screen, version
	LIMIT 50000`

// PostHog returns no more rows than this, so a full answer may be cut short.
const maxScreenUseRows = 50000

// Screens of one feature count together. A screen missing here counts as a feature of its own, under its path.
var screenFeatures = map[string]string{
	"/(tabs)/feed":        "feed",
	"/feed/new":           "feed",
	"/post/[id]":          "feed",
	"/post/edit/[id]":     "feed",
	"/(tabs)/chat":        "chat",
	"/chat/new":           "chat",
	"/chat/[id]":          "chat",
	"/chat/group/[id]":    "chat",
	"/(tabs)/meet":        "people",
	"/(tabs)/meet/people": "people",
	"/(tabs)/meet/map":    "map",
	"/greet":              "greet",
	"/student/[id]":       "student_profile",
	"/students":           "student_search",
	"/follows":            "follows",
	"/(tabs)/study":       "study",
	"/course/[id]":        "study",
	"/professor/[id]":     "professors",
	"/dorm/[id]":          "dorms",
	"/rewards":            "rewards",
	"/notifications":      "notifications",
	"/profile":            "my_profile",
}

// Steps everyone passes once, and a tab that newer versions no longer have.
var ignoredScreens = []string{
	"/", "/(auth)", "/(auth)/university", "/(auth)/otp", "/finish", "/onboarding", "/invite/[code]",
	"/verify", "/verify/otp", "/verify/photo", "/(tabs)/faq",
}

type stringSet map[string]struct{}

type deviceUse struct {
	days    stringSet
	seconds int
}

func (m Module) featureUsage(ctx context.Context) ([]FeatureUsage, error) {
	rows, err := m.requests.Query(ctx, screenUseQuery)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrActivityUnavailable, err)
	}
	if len(rows) >= maxScreenUseRows {
		return nil, fmt.Errorf("%w: more than %d rows of screen use", ErrActivityUnavailable, maxScreenUseRows)
	}

	activeDays := map[string]stringSet{}
	deviceVersions := map[string]stringSet{}
	versionSince := map[string]string{}
	featureVersions := map[string]stringSet{}
	uses := map[string]map[string]*deviceUse{}
	for _, feature := range screenFeatures {
		uses[feature] = map[string]*deviceUse{}
		featureVersions[feature] = stringSet{}
	}
	inApp := stringSet{}

	for _, row := range rows {
		var device, screen, version string
		var days []string
		var seconds int
		if len(row) != 5 {
			return nil, fmt.Errorf("read feature usage: got %d columns", len(row))
		}
		if err := errors.Join(json.Unmarshal(row[0], &device), json.Unmarshal(row[1], &screen), json.Unmarshal(row[2], &version),
			json.Unmarshal(row[3], &days), json.Unmarshal(row[4], &seconds)); err != nil {
			return nil, fmt.Errorf("decode feature usage: %w", err)
		}

		if activeDays[device] == nil {
			activeDays[device], deviceVersions[device] = stringSet{}, stringSet{}
		}
		deviceVersions[device][version] = struct{}{}
		for _, day := range days {
			activeDays[device][day] = struct{}{}
			if since, ok := versionSince[version]; !ok || day < since {
				versionSince[version] = day
			}
		}
		if slices.Contains(ignoredScreens, screen) {
			continue
		}

		inApp[device] = struct{}{}
		feature := screenFeatures[screen]
		if feature == "" {
			feature = screen
		}
		if uses[feature] == nil {
			uses[feature], featureVersions[feature] = map[string]*deviceUse{}, stringSet{}
		}
		featureVersions[feature][version] = struct{}{}
		use := uses[feature][device]
		if use == nil {
			use = &deviceUse{days: stringSet{}}
			uses[feature][device] = use
		}
		use.seconds += seconds
		for _, day := range days {
			use.days[day] = struct{}{}
		}
	}

	usage := make([]FeatureUsage, 0, len(uses))
	for feature, devices := range uses {
		item := FeatureUsage{Feature: feature, Opened: len(devices)}
		// Devices on versions where nobody opened the feature may not have it, so they are not counted against it.
		for device := range inApp {
			for version := range deviceVersions[device] {
				if _, ok := featureVersions[feature][version]; ok {
					item.Active++
					break
				}
			}
		}
		for version := range featureVersions[feature] {
			if since := versionSince[version]; item.Since == nil || since < *item.Since {
				item.Since = &since
			}
		}
		seconds := make([]int, 0, len(devices))
		for device, use := range devices {
			seconds = append(seconds, use.seconds)
			if len(activeDays[device]) > 1 {
				item.CouldReturn++
				if len(use.days) > 1 {
					item.Returned++
				}
			}
		}
		if len(seconds) > 0 {
			slices.Sort(seconds)
			item.MedianSeconds = seconds[len(seconds)/2]
		}
		usage = append(usage, item)
	}
	slices.SortFunc(usage, func(a, b FeatureUsage) int {
		return cmp.Or(cmp.Compare(b.Opened, a.Opened), cmp.Compare(a.Feature, b.Feature))
	})
	return usage, nil
}
