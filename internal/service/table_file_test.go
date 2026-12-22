package service

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func tableValue(text string) *string { return &text }

func TestTableFileRoundTrip(t *testing.T) {
	f := TableFile{Columns: []string{"列"}, Rows: [][]*string{
		{nil}, {tableValue("")}, {tableValue("中文,\n\"引号\"")}, {tableValue(`\N`)}, {tableValue(`\\share`)}, {tableValue("9876543210987654321")},
	}}
	for _, format := range []string{"csv", "json"} {
		data, err := EncodeTableFile(format, f)
		if err != nil {
			t.Fatal(err)
		}
		if format == "csv" && !bytes.HasPrefix(data, []byte("\ufeff")) {
			t.Fatal("missing UTF-8 BOM")
		}
		got, err := ParseTableFile(format, data)
		if err != nil || !reflect.DeepEqual(got, f) {
			t.Fatalf("%s roundtrip %#v %v", format, got, err)
		}
	}
}

func TestTableFileJSONExactValues(t *testing.T) {
	f, err := ParseTableFile("json", []byte(`[{"title":"一","id":999999999999999999999,"state":null},{"state":false,"id":2,"title":{"name":"二"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.Columns, ",") != "id,state,title" || *f.Rows[0][0] != "999999999999999999999" || f.Rows[0][1] != nil || *f.Rows[1][1] != "false" || *f.Rows[1][2] != `{"name":"二"}` {
		t.Fatalf("unexpected data %#v", f)
	}
}

func TestTableFileRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct{ format, data string }{
		{"csv", "重复,重复\nx,y"}, {"csv", "a,b\n1"}, {"csv", "a\n\xff"}, {"csv", "a\n"}, {"csv", "a\n" + strings.Repeat("b\n", MaxTransferRows+1)},
		{"json", `[{"id":0,"id":1}]`}, {"json", `[{"id":0},{"ID":1}]`}, {"json", `[{"id":0}] []`}, {"json", `[{"id":0}`}, {"json", `[]`}, {"json", `[null]`}, {"xlsx", "test"},
	} {
		if _, err := ParseTableFile(tc.format, []byte(tc.data)); err == nil {
			t.Errorf("accepted %s %.30s", tc.format, tc.data)
		}
	}
	if _, err := ParseTableFile("csv", make([]byte, MaxTableFileBytes+1)); err == nil {
		t.Error("accepted oversized input")
	}
	if _, err := EncodeTableFile("json", TableFile{Columns: []string{"id"}, Rows: [][]*string{{}}}); err == nil {
		t.Error("wrong row shape")
	}
}

func TestEncodeTableExportScript(t *testing.T) {
	data, err := EncodeTableExport("sql", `{"script":"INSERT INTO t VALUES ('中文', NULL);\n"}`)
	if err != nil || string(data) != "INSERT INTO t VALUES ('中文', NULL);\n" {
		t.Fatalf("invalid script %q, %v", data, err)
	}
	for _, payload := range []string{`{}`, `{"script":"\u0000"}`, `{"script":"   "}`, `{"script":"` + strings.Repeat("t", MaxTableFileBytes+1) + `"}`} {
		if _, err := EncodeTableExport("sql", payload); err == nil {
			t.Error("accepted invalid SQL file")
		}
	}
	if _, err := EncodeTableExport("csv", `{"columns":["id"],"rows":[["123"]]}`); err != nil {
		t.Fatal(err)
	}
}
