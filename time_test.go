package regex2json_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"gitlab.com/tozd/regex2json"
)

var testLayouts = map[string]string{ //nolint:gochecknoglobals
	"ANSIC":       time.ANSIC,
	"UnixDate":    time.UnixDate,
	"RubyDate":    time.RubyDate,
	"RFC822":      time.RFC822,
	"RFC822Z":     time.RFC822Z,
	"RFC850":      time.RFC850,
	"RFC1123":     time.RFC1123,
	"RFC1123Z":    time.RFC1123Z,
	"RFC3339":     time.RFC3339,
	"RFC3339Nano": time.RFC3339Nano,
	"Kitchen":     time.Kitchen,
	"Stamp":       time.Stamp,
	"StampMilli":  time.StampMilli,
	"StampMicro":  time.StampMicro,
	"StampNano":   time.StampNano,
	"DateTime":    time.DateTime,
	"DateOnly":    time.DateOnly,
	"TimeOnly":    time.TimeOnly,
}

func TestLayoutsWithoutYear(t *testing.T) {
	t.Parallel()

	assert.Equal(t, map[string]bool{
		"Kitchen":    true,
		"Stamp":      true,
		"StampMicro": true,
		"StampMilli": true,
		"StampNano":  true,
		"TimeOnly":   true,
	}, regex2json.TestingLayoutsWithoutYear(testLayouts))
}

func TestLayoutsWithoutMonth(t *testing.T) {
	t.Parallel()

	assert.Equal(t, map[string]bool{
		"Kitchen":  true,
		"TimeOnly": true,
	}, regex2json.TestingLayoutsWithoutMonth(testLayouts))
}

func TestLayoutsWithoutDay(t *testing.T) {
	t.Parallel()

	assert.Equal(t, map[string]bool{
		"Kitchen":  true,
		"TimeOnly": true,
	}, regex2json.TestingLayoutsWithoutDay(testLayouts))
}
