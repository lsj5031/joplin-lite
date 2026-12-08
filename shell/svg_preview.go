package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Caps for an SVG in a note. An icon should not be able to spend the parser on
// a million elements, a canvas measured in kilometres, or an entity expansion,
// so an attachment over any of these shows its placeholder instead.
const (
	svgMaxBytes     = 1 << 20
	svgMaxElements  = 5000
	svgMaxDimension = 20000
)

// parseSVGAttachment parses a resource's SVG through MyGO's own parser, after
// checking the document against the caps above.
func parseSVGAttachment(data []byte) (ui.ImageSource, error) {
	if err := checkSVGLimits(data); err != nil {
		return nil, err
	}
	return ui.ParseSVG(data)
}

func checkSVGLimits(data []byte) error {
	if len(data) > svgMaxBytes {
		return fmt.Errorf("svg: %d bytes is over the %d byte limit", len(data), svgMaxBytes)
	}
	// A document type declaration can define entities that expand far past the
	// bytes read, so it is refused rather than counted.
	lower := bytes.ToLower(data)
	if bytes.Contains(lower, []byte("<!doctype")) || bytes.Contains(lower, []byte("<!entity")) {
		return fmt.Errorf("svg: document type declarations are not previewed")
	}
	elements := 0
	largest := 0.0
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("svg: %w", err)
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		elements++
		if elements > svgMaxElements {
			return fmt.Errorf("svg: more than %d elements", svgMaxElements)
		}
		if start.Name.Local == "svg" {
			largest = max(largest, svgDimension(start.Attr))
		}
	}
	if largest > svgMaxDimension {
		return fmt.Errorf("svg: a %g unit side is over the %d limit", largest, svgMaxDimension)
	}
	return nil
}

// svgDimension is the largest side a root <svg> declares, in user units.
// Percentages and other unitless references read as 0 and pass.
func svgDimension(attrs []xml.Attr) float64 {
	var largest float64
	for _, attr := range attrs {
		switch attr.Name.Local {
		case "width", "height":
			largest = max(largest, svgNumber(attr.Value))
		case "viewBox":
			if fields := strings.Fields(attr.Value); len(fields) == 4 {
				largest = max(largest, svgNumber(fields[2]), svgNumber(fields[3]))
			}
		}
	}
	return largest
}

// svgNumber reads the leading number of a length such as "1200" or "12px".
func svgNumber(s string) float64 {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && (s[end] == '+' || s[end] == '-' || s[end] == '.' || (s[end] >= '0' && s[end] <= '9')) {
		end++
	}
	value, err := strconv.ParseFloat(s[:end], 64)
	if err != nil {
		return 0
	}
	return value
}
