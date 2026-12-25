package main

import (
	"bytes"
	"html/template"
	"testing"
)

func TestTemplate(t *testing.T) {
	tmpl, err := template.ParseFS(views, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []Page{{Mode: "dashboard"}, {Mode: "list", Entity: entities[0]}, {Mode: "form", Entity: entities[0], Inputs: []Input{{Field: entities[0].Fields[0]}}}} {
		var b bytes.Buffer
		if err := tmpl.ExecuteTemplate(&b, "index.html", p); err != nil {
			t.Fatal(err)
		}
	}
}
func TestValidation(t *testing.T) {
	if validate(Field{Kind: "number"}, "NaN") || validate(Field{Kind: "date"}, "2026-02-30") || !validate(Field{Kind: "select"}, "3") {
		t.Fatal("validation")
	}
}
