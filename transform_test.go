package regex2json_test

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/tozd/regex2json"
)

func TestTransform(t *testing.T) {
	t.Parallel()

	for i, tt := range Tests {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()

			// We have to use some prefix so that no line is an empty line.
			re := strings.Builder{}
			re.WriteString("test")
			in := bytes.Buffer{}
			in.WriteString("test")
			for _, exp := range tt.Exps {
				re.WriteString(":(?P<")
				re.WriteString(exp.Expression)
				re.WriteString(">.*)")
				in.WriteString(":")
				in.WriteString(exp.Value)
			}
			in.WriteString("\n")
			r, err := regexp.Compile(re.String())
			require.NoError(t, err)
			out := bytes.Buffer{}
			outerr := bytes.Buffer{}
			l := bytes.Buffer{}
			warnLogger := log.New(&l, "warning: ", 0)
			err = regex2json.Transform(r, &in, &out, &outerr, warnLogger)
			require.NoError(t, err, "% -+#.1v", err)
			if tt.Expected == "" {
				assert.Equal(t, tt.Expected, out.String())
			} else {
				assert.Equal(t, tt.Expected+"\n", out.String())
			}
			assert.Empty(t, outerr.String())
			lString := l.String()
			if lString != "" {
				for i, logLine := range strings.Split(strings.TrimRight(lString, "\n"), "\n") {
					if i < len(tt.Errors) {
						assert.True(t, strings.HasSuffix(logLine, tt.Errors[i]), "expected: %s, got: %s", tt.Errors[i], logLine)
					} else {
						assert.Fail(t, "unexpected log message: "+logLine)
					}
				}
			} else if len(tt.Errors) > 0 {
				assert.Fail(t, "expected log messages")
			}
		})
	}
}

func TestUnmatchedTransform(t *testing.T) {
	t.Parallel()

	r := regexp.MustCompile(`test`)
	in := bytes.Buffer{}
	_, err := in.WriteString(`foobar`)
	require.NoError(t, err)
	out := bytes.Buffer{}
	outerr := bytes.Buffer{}
	l := bytes.Buffer{}
	warnLogger := log.New(&l, "warning: ", 0)
	err = regex2json.Transform(r, &in, &out, &outerr, warnLogger)
	require.NoError(t, err, "% -+#.1v", err)
	assert.Empty(t, out.String())
	assert.Equal(t, "foobar\n", outerr.String())
	assert.Empty(t, l.String())
}

func TestOptionalJSON(t *testing.T) {
	t.Parallel()

	r := regexp.MustCompile(`^\s*(?:(?P<___json___optional>\{.*\})|(?P<msg___optional>.+?))\s*$`)
	for i, tt := range []struct {
		Input    string
		Expected string
	}{
		{`foobar`, `{"msg":"foobar"}`},
		{``, ``},
		{`{}`, ``},
		{`{"x":1}`, `{"x":1}`},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()

			in := bytes.Buffer{}
			_, err := in.WriteString(tt.Input)
			require.NoError(t, err)
			out := bytes.Buffer{}
			outerr := bytes.Buffer{}
			l := bytes.Buffer{}
			warnLogger := log.New(&l, "warning: ", 0)
			err = regex2json.Transform(r, &in, &out, &outerr, warnLogger)
			require.NoError(t, err, "% -+#.1v", err)
			if tt.Expected == "" {
				assert.Equal(t, tt.Expected, out.String())
			} else {
				assert.Equal(t, tt.Expected+"\n", out.String())
			}
			assert.Empty(t, outerr.String())
			assert.Empty(t, l.String())
		})
	}
}

func TestLayoutWithoutYear(t *testing.T) {
	t.Parallel()

	r := regexp.MustCompile(`^(?P<time___time__Stamp__RFC3339Milli__UTC__UTC>.*)$`)
	in := bytes.Buffer{}
	_, err := in.WriteString(`Jan 2 15:04:05`)
	require.NoError(t, err)
	out := bytes.Buffer{}
	outerr := bytes.Buffer{}
	l := bytes.Buffer{}
	warnLogger := log.New(&l, "warning: ", 0)
	err = regex2json.Transform(r, &in, &out, &outerr, warnLogger)
	require.NoError(t, err, "% -+#.1v", err)
	expected := fmt.Sprintf("%04d-01-02T15:04:05.000Z", time.Now().UTC().Year())
	assert.Equal(t, `{"time":"`+expected+`"}`+"\n", out.String())
	assert.Empty(t, outerr.String())
	assert.Empty(t, l.String())
}

func TestTransformLongLines(t *testing.T) {
	t.Parallel()

	maxLine := strings.Repeat("a", bufio.MaxScanTokenSize)
	tooLongLine := strings.Repeat("b", bufio.MaxScanTokenSize+1)
	warning := fmt.Sprintf("warning: skipping a line longer than %d bytes\n", bufio.MaxScanTokenSize)

	for i, tt := range []struct {
		Input    string
		Expected string
		Log      string
	}{
		{
			"first\n" + tooLongLine + "\nlast\n",
			`{"x":"first"}` + "\n" + `{"x":"last"}` + "\n",
			warning,
		},
		{
			"first\n" + strings.Repeat("c", 200_000) + "\nlast\n",
			`{"x":"first"}` + "\n" + `{"x":"last"}` + "\n",
			warning,
		},
		{
			"first\n" + tooLongLine,
			`{"x":"first"}` + "\n",
			warning,
		},
		{
			maxLine + "\nlast\n",
			`{"x":"` + maxLine + `"}` + "\n" + `{"x":"last"}` + "\n",
			"",
		},
		{
			"first\n" + maxLine,
			`{"x":"first"}` + "\n" + `{"x":"` + maxLine + `"}` + "\n",
			"",
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()

			r := regexp.MustCompile(`(?P<x>.+)`)
			in := bytes.NewBufferString(tt.Input)
			out := bytes.Buffer{}
			outerr := bytes.Buffer{}
			l := bytes.Buffer{}
			warnLogger := log.New(&l, "warning: ", 0)
			err := regex2json.Transform(r, in, &out, &outerr, warnLogger)
			require.NoError(t, err, "% -+#.1v", err)
			assert.Equal(t, tt.Expected, out.String())
			assert.Empty(t, outerr.String())
			assert.Equal(t, tt.Log, l.String())
		})
	}
}

func TestTransformLongLineWithoutLogger(t *testing.T) {
	t.Parallel()

	r := regexp.MustCompile(`(?P<x>.+)`)
	in := bytes.NewBufferString("first\n" + strings.Repeat("b", bufio.MaxScanTokenSize+1) + "\nlast\n")
	out := bytes.Buffer{}
	outerr := bytes.Buffer{}
	err := regex2json.Transform(r, in, &out, &outerr, nil)
	require.EqualError(t, err, fmt.Sprintf("line too long: maximum is %d bytes", bufio.MaxScanTokenSize))
	assert.ErrorIs(t, err, regex2json.ErrLineTooLong)
	assert.Equal(t, `{"x":"first"}`+"\n", out.String()) //nolint:testifylint
	assert.Empty(t, outerr.String())
}

func TestTransformReadError(t *testing.T) {
	t.Parallel()

	r := regexp.MustCompile(`(?P<x>.+)`)
	in := io.MultiReader(strings.NewReader("first\n"), iotest.ErrReader(io.ErrUnexpectedEOF))
	out := bytes.Buffer{}
	outerr := bytes.Buffer{}
	l := bytes.Buffer{}
	warnLogger := log.New(&l, "warning: ", 0)
	err := regex2json.Transform(r, in, &out, &outerr, warnLogger)
	require.EqualError(t, err, "failed to read input: unexpected EOF")
	assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Equal(t, `{"x":"first"}`+"\n", out.String()) //nolint:testifylint
	assert.Empty(t, outerr.String())
	assert.Empty(t, l.String())
}
