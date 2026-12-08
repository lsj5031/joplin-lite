package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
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

// svgDimension accounts for the viewBox and the viewport MyGO derives when
// only one absolute side is supplied. Percentages have no intrinsic size.
func svgDimension(attrs []xml.Attr) float64 {
	var width, height, boxWidth, boxHeight float64
	var hasWidth, hasHeight bool
	for _, attr := range attrs {
		switch attr.Name.Local {
		case "width":
			width, hasWidth = svgLength(attr.Value)
		case "height":
			height, hasHeight = svgLength(attr.Value)
		case "viewBox":
			var box [4]float64
			rest := attr.Value
			for i := range box {
				rest = strings.TrimLeft(rest, " \r\n\t,")
				number := svgNumber.FindString(rest)
				if number == "" {
					break
				}
				box[i], _ = strconv.ParseFloat(number, 64)
				rest = rest[len(number):]
			}
			boxWidth, boxHeight = box[2], box[3]
		}
	}
	largest := max(width, height, boxWidth, boxHeight)
	if largest > svgMaxDimension {
		return largest
	}
	if boxWidth > 0 && boxHeight > 0 {
		switch {
		case hasWidth && !hasHeight:
			height = width * boxHeight / boxWidth
		case hasHeight && !hasWidth:
			width = height * boxWidth / boxHeight
		}
	}
	return max(width, height, boxWidth, boxHeight)
}

var svgNumber = regexp.MustCompile(`^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

// Absolute length units in the pinned MyGO renderer, in CSS pixels.
var svgLengthUnits = map[string]float64{
	"": 1, "px": 1, "pt": 4.0 / 3, "pc": 16, "in": 96,
	"cm": 96 / 2.54, "mm": 96 / 25.4, "q": 96 / 101.6,
	"em": 16, "rem": 16, "ex": 8,
}

func svgLength(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	number := svgNumber.FindString(value)
	scale, ok := svgLengthUnits[strings.ToLower(value[len(number):])]
	if number == "" || !ok {
		return 0, false
	}
	n, _ := strconv.ParseFloat(number, 64)
	return n * scale, true
}
