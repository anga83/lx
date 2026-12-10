package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-runewidth"
)

var dateFormatSample = time.Date(1999, time.March, 22, 5, 6, 7, 0, time.UTC)

func TestCompileDateFormatRendersDocumentedExamples(t *testing.T) {
	tests := []struct {
		pattern string
		want    string
	}{
		{"EEEE, MMMM d, yyyy", "Monday, March 22, 1999"},
		{"M/d/yy h:mm a", "3/22/99 5:06 AM"},
		{"MMM d, yyyy hh:mm:ss", "Mar 22, 1999 05:06:07"},
		// The default notation must keep its meaning when typed verbatim.
		{"YYYY-MM-DD HH:mm", "1999-03-22 05:06"},
		// Case-insensitive except M (month), m (minute), and S (fraction).
		{"yyyy-mm-dd", "1999-06-22"},
		{"EEEE, mmmm d, yyyy", "Monday, 06 22, 1999"},
		// Without an "a" field, hour patterns use the 24-hour clock.
		{"hh:mm", "05:06"},
		{"dd.MM.yyyy HH:mm", "22.03.1999 05:06"},
		{"yy", "99"},
		{"M/d/yyyy", "3/22/1999"},
		{"EEE, MMM d", "Mon, Mar 22"},
		{"h:mm:ss a", "5:06:07 AM"},
		{"hh:mm a", "05:06 AM"},
		{"HH:mm:ss.SSS", "05:06:07.000"},
		{"yyyy-MM-dd'T'HH:mm:ss", "1999-03-22T05:06:07"},
		{"yyyy-MM-ddTHH:mm", "1999-03-22T05:06"},
		{"HH:mm 'Uhr'", "05:06 Uhr"},
		{"yyyy-MM-dd zzz", "1999-03-22 UTC"},
		{"yyyy-MM-dd XXX", "1999-03-22 +00:00"},
	}
	for _, test := range tests {
		compiled := compileDateFormat(test.pattern)
		if compiled == nil {
			t.Errorf("compileDateFormat(%q) = nil, want a formatter", test.pattern)
			continue
		}
		if got := compiled.format(dateFormatSample); got != test.want {
			t.Errorf("compileDateFormat(%q).format(sample) = %q, want %q", test.pattern, got, test.want)
		}
	}
}

func TestCompileDateFormatRejectsPatternsWithoutDateFields(t *testing.T) {
	tests := []string{"", "   ", "12:34", "'only quoted text'", "yyyy-MM-dd 'unterminated"}
	for _, pattern := range tests {
		if compiled := compileDateFormat(pattern); compiled != nil {
			t.Errorf("compileDateFormat(%q) = a formatter, want nil", pattern)
		}
	}
}

func TestLoadConfigParsesDateFormatSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	content := "date-format: DD.MM.YYYY HH:mm\nrelative-format: true\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := loadConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.dateFormat != "DD.MM.YYYY HH:mm" {
		t.Errorf("dateFormat = %q, want %q", config.dateFormat, "DD.MM.YYYY HH:mm")
	}
	if !config.relativeFormat {
		t.Error("relativeFormat = false, want true")
	}

	missing, err := loadConfigFile(filepath.Join(t.TempDir(), "missing.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if missing.dateFormat != "" || missing.relativeFormat {
		t.Errorf("defaults = %q, %v, want \"\", false", missing.dateFormat, missing.relativeFormat)
	}
}

func newDateFormatModel(t *testing.T, mutate func(*appConfig)) model {
	t.Helper()
	config := defaultConfig()
	if mutate != nil {
		mutate(&config)
	}
	return newModelWithConfig(".", config)
}

func TestColumnValueUsesConfiguredDateFormat(t *testing.T) {
	item := entry{name: "a.txt", modTime: dateFormatSample}
	model := newDateFormatModel(t, func(config *appConfig) {
		config.dateFormat = "DD.MM.YYYY HH:mm"
	})
	if got := model.columnValue(item, columnModified, 80); got != "22.03.1999 05:06" {
		t.Errorf("columnValue(modified) = %q, want %q", got, "22.03.1999 05:06")
	}
	if got := model.columnValue(item, columnCreation, 80); got != "—" {
		t.Errorf("columnValue(creation without birth time) = %q, want %q", got, "—")
	}
}

func TestInvalidDateFormatSilentlyFallsBackToDefault(t *testing.T) {
	item := entry{name: "a.txt", modTime: dateFormatSample}
	model := newDateFormatModel(t, func(config *appConfig) {
		config.dateFormat = "12:34"
	})
	if got := model.columnValue(item, columnModified, 80); got != "1999-03-22 05:06" {
		t.Errorf("columnValue(modified) = %q, want the default %q", got, "1999-03-22 05:06")
	}
}

func TestRelativeFormatLabelsTodayAndYesterday(t *testing.T) {
	original := nowFunc
	defer func() { nowFunc = original }()
	now := time.Date(2026, time.December, 6, 10, 30, 0, 0, time.Local)
	nowFunc = func() time.Time { return now }

	tests := []struct {
		date    time.Time
		want    string
		wantRel bool
	}{
		{time.Date(2026, time.December, 6, 5, 6, 0, 0, time.Local), "Today, 05:06", true},
		{time.Date(2026, time.December, 5, 23, 59, 0, 0, time.Local), "Yesterday, 23:59", true},
		{time.Date(2026, time.December, 4, 5, 6, 0, 0, time.Local), "2026-12-04 05:06", false},
		{time.Date(2027, time.January, 1, 0, 0, 0, 0, time.Local), "2027-01-01 00:00", false},
	}
	model := newDateFormatModel(t, func(config *appConfig) {
		config.relativeFormat = true
	})
	for _, test := range tests {
		item := entry{name: "a.txt", modTime: test.date}
		got := model.columnValue(item, columnModified, 80)
		if got != test.want {
			t.Errorf("columnValue(modified) for %s = %q, want %q", test.date, got, test.want)
		}
	}
}

func TestRelativeFormatUsesAMPMWhenConfigured(t *testing.T) {
	original := nowFunc
	defer func() { nowFunc = original }()
	nowFunc = func() time.Time {
		return time.Date(2026, time.December, 6, 10, 30, 0, 0, time.Local)
	}
	item := entry{name: "a.txt", modTime: time.Date(2026, time.December, 6, 17, 6, 0, 0, time.Local)}
	model := newDateFormatModel(t, func(config *appConfig) {
		config.dateFormat = "M/d/yy h:mm a"
		config.relativeFormat = true
	})
	if got := model.columnValue(item, columnModified, 80); got != "Today, 5:06 PM" {
		t.Errorf("columnValue(modified) = %q, want %q", got, "Today, 5:06 PM")
	}
	older := entry{name: "b.txt", modTime: time.Date(1999, time.March, 22, 5, 6, 0, 0, time.Local)}
	if got := model.columnValue(older, columnModified, 80); got != "3/22/99 5:06 AM" {
		t.Errorf("columnValue(modified) for an older date = %q, want %q", got, "3/22/99 5:06 AM")
	}
}

func TestPreferredColumnWidthFitsConfiguredDateFormat(t *testing.T) {
	model := newDateFormatModel(t, func(config *appConfig) {
		config.dateFormat = "EEEE, MMMM d, yyyy"
	})
	item := entry{name: "a.txt", modTime: dateFormatSample}
	model.entries = []entry{item}
	preferred := preferredColumnWidth(model, columnModified)
	valueWidth := runewidth.StringWidth(model.columnValue(item, columnModified, 16))
	if preferred < valueWidth {
		t.Errorf("preferredColumnWidth = %d, want at least the formatted value width %d", preferred, valueWidth)
	}
}

func TestPrintModeUsesConfiguredDateFormat(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := defaultConfig()
	config.dateFormat = "DD.MM.YYYY"

	var out bytes.Buffer
	if err := runPrintMode(root, config, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "NAME") {
		t.Errorf("print output is missing the header:\n%s", out.String())
	}
	entries, err := loadEntries(root, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	compiled := compileDateFormat("DD.MM.YYYY")
	if compiled == nil {
		t.Fatal("DD.MM.YYYY should compile")
	}
	found := false
	for _, item := range entries {
		if !item.isParent && strings.Contains(out.String(), compiled.format(item.modTime)) {
			found = true
		}
	}
	if !found {
		t.Errorf("print output should use the configured date format:\n%s", out.String())
	}
}
