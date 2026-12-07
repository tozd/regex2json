package regex2json

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"regexp"
)

// CompileExpressions compiles all names of named capture groups into a slice of Expressions.
// The Expression at index 0 is nil and should be skipped as it corresponds to the entire regexp match.
func CompileExpressions(r *regexp.Regexp) ([]*Expression, error) {
	expressions := make([]*Expression, 0)

	for i, expression := range r.SubexpNames() {
		// We skip the entire regexp match at index 0.
		if i == 0 {
			expressions = append(expressions, nil)
			continue
		}

		if expression == "" {
			return nil, fmt.Errorf("%w: expression missing", ErrInvalidCaptureGroup)
		}

		s, err := NewExpression(expression)
		if err != nil {
			return nil, err
		}
		expressions = append(expressions, s)
	}

	return expressions, nil
}

// maxLineLength is the maximum length of a line Transform processes. It matches the default
// maximum token size of bufio.Scanner.
const maxLineLength = bufio.MaxScanTokenSize

// readLine reads a single line (without the end-of-line marker) from reader.
//
// If the line is longer than maxLength bytes, the whole line is consumed and discarded,
// tooLong is set to true, and the returned line is nil, so that reading can continue
// with the following line.
//
// A line can be returned together with an error (e.g., one wrapping io.EOF when the input ends
// without an end-of-line marker), so the caller should process the line before handling the error.
func readLine(reader *bufio.Reader, maxLength int) ([]byte, bool, error) {
	var line []byte
	tooLong := false
	for {
		fragment, isPrefix, err := reader.ReadLine()
		if err != nil {
			return line, tooLong, fmt.Errorf("failed to read input: %w", err)
		}
		if !tooLong {
			if len(line)+len(fragment) > maxLength {
				tooLong = true
				line = nil
			} else {
				// ReadLine returns a slice valid only until the next read, so appending copies it.
				line = append(line, fragment...)
			}
		}
		if !isPrefix {
			return line, tooLong, nil
		}
	}
}

// Transform reads lines from in, matching every line with regexp r. If line matches, values from
// captured named groups are mapped into output JSON which is then written out to matched writer.
// If the line does not match, it is written to unmatched writer.
//
// Capture groups' names are compiled into Expressions and describe how are matched values mapped
// and transformed into output JSON. See [Expression] for details on the syntax and [Library] for
// available operators.
//
// If logger is provided, any error (e.g., a failed expression) is logged to it while the rest
// of the output JSON is still written out.
// If logger is not provided, the error is returned as error of the function, aborting the transformation.
//
// Lines longer than 64 KiB are not processed. If logger is provided, such a line is skipped
// with a warning logged to it and processing continues with the following lines. If logger is
// not provided, ErrLineTooLong is returned.
//
// If regexp r can match multiple times per line, all matches are combined together into
// the same one JSON output per line.
func Transform(r *regexp.Regexp, in io.Reader, matched, unmatched io.Writer, logger *log.Logger) error {
	expressions, err := CompileExpressions(r)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCompilingExpressions, err)
	}

	encoder := json.NewEncoder(matched)
	encoder.SetEscapeHTML(false)

	// We use bufio.Reader instead of bufio.Scanner so that lines which are too long can be skipped
	// and processing can continue with the following lines. bufio.Scanner stops at the first line
	// which is too long and cannot resume.
	reader := bufio.NewReaderSize(in, maxLineLength)

	for {
		line, tooLong, readErr := readLine(reader, maxLineLength)

		if tooLong {
			if logger != nil {
				logger.Printf("skipping a line longer than %d bytes", maxLineLength)
			} else {
				return fmt.Errorf("%w: maximum is %d bytes", ErrLineTooLong, maxLineLength)
			}
		}

		if len(line) > 0 {
			err := transformLine(r, expressions, encoder, unmatched, logger, line)
			if err != nil {
				return err
			}
		}

		// readLine can return a line together with an error, so we handle
		// the error only after the line has been processed.
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

// transformLine matches line with regexp r and writes the output JSON to encoder.
// If the line does not match, it is written to unmatched writer.
// Errors are logged to logger or returned, as described for Transform.
func transformLine(r *regexp.Regexp, expressions []*Expression, encoder *json.Encoder, unmatched io.Writer, logger *log.Logger, line []byte) error {
	output := map[string]any{}

	matches := r.FindAllSubmatch(line, -1)
	if len(matches) == 0 {
		_, err := unmatched.Write(append(line, '\n'))
		if err != nil {
			if logger != nil {
				logger.Printf(`failed to write unmatched line "%s": %s`, line, err)
			} else {
				return fmt.Errorf(`failed to write unmatched line "%s": %w`, line, err)
			}
		}
		return nil
	}

	for _, match := range matches {
		for i, value := range match {
			// Nil expressions we skip.
			if expressions[i] == nil {
				continue
			}

			v := string(value)

			err := expressions[i].Apply(output, v)
			if err != nil {
				if logger != nil {
					logger.Printf(`failed to apply expression "%s" for value "%s" and line "%s": %s`, expressions[i].String(), v, line, err)
				} else {
					return fmt.Errorf(`failed to apply expression "%s" for value "%s" and line "%s": %w`, expressions[i].String(), v, line, err)
				}
			}
		}
	}

	// We do not output empty objects.
	if len(output) == 0 {
		return nil
	}

	err := encoder.Encode(output)
	if err != nil {
		return fmt.Errorf("failed to write json: %w", err)
	}

	return nil
}
