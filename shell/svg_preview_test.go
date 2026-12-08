package main

import (
	"strings"
	"testing"
)

// svgDoc wraps body in a minimal SVG document.
func svgDoc(attrs, body string) []byte {
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" ` + attrs + `>` + body + `</svg>`)
}

func TestParseSVGAttachmentAcceptsASmallSVG(t *testing.T) {
	src, err := parseSVGAttachment(svgDoc(`viewBox="0 0 36 36"`, `<rect width="36" height="36" fill="#567"/>`))
	if err != nil {
		t.Fatalf("parseSVGAttachment: %v", err)
	}
	if src == nil {
		t.Fatal("parseSVGAttachment returned no image")
	}
}

func TestParseSVGAttachmentRejectsMalformedSVG(t *testing.T) {
	// An unclosed element is a parse error, not a partial drawing.
	if _, err := parseSVGAttachment([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect></svg>`)); err == nil {
		t.Fatal("a malformed SVG was accepted")
	}
}

func TestParseSVGAttachmentRejectsDoctypeAndEntities(t *testing.T) {
	for _, src := range [][]byte{
		[]byte(`<!DOCTYPE svg [<!ENTITY a "aaaa">]><svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`),
		[]byte(`<!doctype svg><svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`),
	} {
		if _, err := parseSVGAttachment(src); err == nil {
			t.Fatalf("a document type declaration was accepted: %.40q", src)
		}
	}
}

func TestParseSVGAttachmentRejectsElementBomb(t *testing.T) {
	var b strings.Builder
	for range svgMaxElements + 1 {
		b.WriteString("<rect/>")
	}
	if _, err := parseSVGAttachment(svgDoc(`viewBox="0 0 10 10"`, b.String())); err == nil {
		t.Fatalf("a %d element document was accepted", svgMaxElements+1)
	}
}

func TestParseSVGAttachmentRejectsOversizedCanvas(t *testing.T) {
	for _, attrs := range []string{
		`width="40000" height="10"`,
		`viewBox="0 0 40000 10"`,
		`viewBox="0,0,40000,10"`,
		`width="3e4px"`,
		`height="300in"`,
		`width="200" viewBox="0 0 1 200"`,
	} {
		if _, err := parseSVGAttachment(svgDoc(attrs, `<rect/>`)); err == nil {
			t.Fatalf("a canvas over %d units was accepted: %s", svgMaxDimension, attrs)
		}
	}
	// Percentages are not a size in units and stay allowed.
	if _, err := parseSVGAttachment(svgDoc(`width="100%" height="100%"`, `<rect/>`)); err != nil {
		t.Fatalf("a percentage-sized SVG was rejected: %v", err)
	}
}

func TestParseSVGAttachmentRejectsOversizedBytes(t *testing.T) {
	src := svgDoc(`viewBox="0 0 10 10"`, "<!--"+strings.Repeat(" ", svgMaxBytes)+"-->")
	if _, err := parseSVGAttachment(src); err == nil {
		t.Fatalf("a %d byte SVG was accepted", len(src))
	}
}
