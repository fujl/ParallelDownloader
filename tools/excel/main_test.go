package main

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestGetCell(t *testing.T) {
	row := []string{"a", "b"}
	if got := getCell(row, 1); got != "b" {
		t.Errorf("got %q", got)
	}
	if got := getCell(row, -1); got != "" {
		t.Errorf("negative index: got %q", got)
	}
	if got := getCell(row, 5); got != "" {
		t.Errorf("out of range: got %q", got)
	}
}

func TestParseIntCell(t *testing.T) {
	no, err := parseIntCell([]string{" 42 "}, 0)
	if err != nil || no != 42 {
		t.Fatalf("got (%d, %v)", no, err)
	}
	if _, err := parseIntCell([]string{"abc"}, 0); err == nil {
		t.Fatal("expected error")
	}
	if _, err := parseIntCell([]string{}, 0); err == nil {
		t.Fatal("expected error for missing cell")
	}
}

func TestParseFloatFromString(t *testing.T) {
	cases := []struct {
		in      string
		want    float64
		wantErr bool
	}{
		{"", 0, false},
		{"   ", 0, false},
		{" 1.25 ", 1.25, false},
		{"abc", 0, true},
	}
	for _, c := range cases {
		got, err := parseFloatFromString(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("%q: expected error", c.in)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%q: got (%v, %v), want %v", c.in, got, err, c.want)
		}
	}
}

func TestConvertToTitle(t *testing.T) {
	cases := []struct {
		col  int
		row  int
		want string
	}{
		{0, 0, "A1"},
		{1, 0, "B1"},
		{25, 0, "Z1"},
		{26, 0, "AA1"},
		{27, 1, "AB2"},
		{51, 0, "AZ1"},
		{52, 0, "BA1"},
		{701, 0, "ZZ1"},
		{702, 0, "AAA1"},
		{-1, 0, "A1"},
	}
	for _, c := range cases {
		if got := convertToTitle(c.col, c.row); got != c.want {
			t.Errorf("convertToTitle(%d, %d) = %q, want %q", c.col, c.row, got, c.want)
		}
	}
}

func TestFindProjectName(t *testing.T) {
	rows := [][]string{
		{"h"}, {"h"}, {"h"}, {"h"}, {"h"},
		{"1", "ProjA"},
		{"2", "ProjB"},
	}
	pos, err := findProjectName(rows, "ProjB")
	if err != nil || pos != 6 {
		t.Fatalf("got (%d, %v)", pos, err)
	}
	if _, err := findProjectName(rows, "Missing"); err == nil {
		t.Fatal("expected not exist error")
	}
}

func makeFirstRows(rows ...[]string) [][]string {
	first := [][]string{{"h"}, {"h"}, {"h"}, {"h"}, {"h"}}
	return append(first, rows...)
}

func TestOperFirstRowsLeftFillPlaceholder(t *testing.T) {
	first := makeFirstRows(
		[]string{"1", "ProjA"},
		[]string{"2"},
		[]string{"3", "TEMPLATE"},
	)
	got, err := operFirstRowsLeft(first, []string{"", "ProjB", "c", "1.5", "2.5"})
	if err != nil {
		t.Fatal(err)
	}
	row := got[6]
	want := []string{"2", "ProjB", "c", "1.5", "2.5"}
	for i := range want {
		if row[i] != want[i] {
			t.Fatalf("row = %v, want %v", row, want)
		}
	}
}

func TestOperFirstRowsLeftInsertBeforeTemplate(t *testing.T) {
	first := makeFirstRows(
		[]string{"1", "ProjA"},
		[]string{"2", "TEMPLATE"},
	)
	got, err := operFirstRowsLeft(first, []string{"", "ProjB", "c", "1.5"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 8 {
		t.Fatalf("len = %d, want 8", len(got))
	}
	if got[6][0] != "2" || got[6][1] != "ProjB" || got[6][3] != "1.5" || got[6][4] != "" {
		t.Fatalf("inserted row = %v", got[6])
	}
	if got[7][1] != "TEMPLATE" {
		t.Fatalf("template row should move to the end, got %v", got[7])
	}
}

func TestOperFirstRowsLeftErrors(t *testing.T) {
	if _, err := operFirstRowsLeft([][]string{{"h"}}, []string{"", "P"}); err == nil {
		t.Error("expected error for too few rows")
	}

	first := makeFirstRows(
		[]string{"bad", ""},
		[]string{"3", "TEMPLATE"},
	)
	if _, err := operFirstRowsLeft(first, []string{"", "P"}); err == nil {
		t.Error("expected error for non-numeric previous number")
	}

	first = makeFirstRows(
		[]string{"bad", "ProjA"},
		[]string{"3", "TEMPLATE"},
	)
	if _, err := operFirstRowsLeft(first, []string{"", "P"}); err == nil {
		t.Error("expected error for non-numeric number on insert")
	}
}

func TestOperRow(t *testing.T) {
	first := makeFirstRows(
		[]string{"1", "ProjA", "c", "1.00", "2.00"},
		[]string{"2"},
		[]string{"3", "TEMPLATE"},
	)
	rows := [][]string{
		{"h"}, {"h"}, {"h"}, {"h"}, {"h"},
		{"1", "ProjA", "c", "2.00", "3.00"},
		{"2", "ProjB", "c", "4.00", "5.00"},
		{"3", "TOTAL"},
	}
	got, err := operRow(first, rows)
	if err != nil {
		t.Fatal(err)
	}
	if got[5][3] != "3.00" || got[5][4] != "5.00" {
		t.Fatalf("ProjA row = %v", got[5])
	}
	if got[6][1] != "ProjB" || got[6][3] != "4.00" || got[6][4] != "5.00" {
		t.Fatalf("ProjB row = %v", got[6])
	}

	badRows := [][]string{
		{"h"}, {"h"}, {"h"}, {"h"}, {"h"},
		{"1", "ProjA", "c", "abc", "3.00"},
		{"2", "TOTAL"},
	}
	if _, err := operRow(first, badRows); err == nil {
		t.Fatal("expected error for invalid works value")
	}

	badTotal := [][]string{
		{"h"}, {"h"}, {"h"}, {"h"}, {"h"},
		{"1", "ProjA", "c", "1.00", "abc"},
		{"2", "TOTAL"},
	}
	if _, err := operRow(first, badTotal); err == nil {
		t.Fatal("expected error for invalid total value")
	}
}

func buildWorkbook(t *testing.T, path string, sheets map[string][][]interface{}) {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for name, rows := range sheets {
		if name != "Sheet1" {
			if _, err := f.NewSheet(name); err != nil {
				t.Fatal(err)
			}
		}
		for i, row := range rows {
			cell, err := excelize.CoordinatesToCellName(1, i+1)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.SetSheetRow(name, cell, &row); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
}

func headerRows(n int) [][]interface{} {
	rows := make([][]interface{}, n)
	for i := range rows {
		rows[i] = []interface{}{"h"}
	}
	return rows
}

func sheetRows(extra ...[]interface{}) [][]interface{} {
	rows := headerRows(startIndex)
	return append(rows, extra...)
}

func TestOpenExcelMergeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inFile := filepath.Join(dir, "in.xlsx")
	outFile := filepath.Join(dir, "out.xlsx")

	buildWorkbook(t, inFile, map[string][][]interface{}{
		"2": sheetRows(
			[]interface{}{"1", "ProjA", "c", "1.00", "2.00"},
			[]interface{}{"2"},
			[]interface{}{"3", "TEMPLATE"},
		),
		"3": sheetRows(
			[]interface{}{"1", "ProjA", "c", "2.00", "3.00"},
			[]interface{}{"2", "ProjB", "c", "4.00", "5.00"},
			[]interface{}{"3", "TOTAL"},
		),
	})

	err := openExcel(excelExport{
		inFile:     inFile,
		outFile:    outFile,
		summary:    "2",
		startSheet: 3,
		endSheet:   74,
	})
	if err != nil {
		t.Fatal(err)
	}

	out, err := excelize.OpenFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	rows, err := out.GetRows("1")
	if err != nil {
		t.Fatal(err)
	}

	assertRow := func(idx int, want []string) {
		t.Helper()
		if idx >= len(rows) {
			t.Fatalf("row %d missing, rows=%v", idx, rows)
		}
		for j, w := range want {
			if got := getCell(rows[idx], j); got != w {
				t.Fatalf("row %d col %d = %q, want %q (row=%v)", idx, j, got, w, rows[idx])
			}
		}
	}
	assertRow(5, []string{"1", "ProjA", "c", "3.00", "5.00"})
	assertRow(6, []string{"2", "ProjB", "c", "4.00", "5.00"})
	assertRow(7, []string{"3", "TEMPLATE"})
}

func TestOpenExcelInsertWithoutPlaceholder(t *testing.T) {
	dir := t.TempDir()
	inFile := filepath.Join(dir, "in.xlsx")
	outFile := filepath.Join(dir, "out.xlsx")

	buildWorkbook(t, inFile, map[string][][]interface{}{
		"2": sheetRows(
			[]interface{}{"1", "ProjA", "c", "1.00", "2.00"},
			[]interface{}{"2", "TEMPLATE"},
		),
		"3": sheetRows(
			[]interface{}{"1", "ProjB", "c", "4.00", "5.00"},
			[]interface{}{"2", "TOTAL"},
		),
	})

	if err := openExcel(excelExport{inFile: inFile, outFile: outFile, summary: "2", startSheet: 3, endSheet: 74}); err != nil {
		t.Fatal(err)
	}

	out, err := excelize.OpenFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	rows, err := out.GetRows("1")
	if err != nil {
		t.Fatal(err)
	}
	if getCell(rows[6], 0) != "2" || getCell(rows[6], 1) != "ProjB" || getCell(rows[6], 3) != "4.00" {
		t.Fatalf("inserted row = %v", rows[6])
	}
	if getCell(rows[7], 1) != "TEMPLATE" {
		t.Fatalf("template row = %v", rows[7])
	}
}

func TestOpenExcelErrors(t *testing.T) {
	dir := t.TempDir()
	if err := openExcel(excelExport{inFile: filepath.Join(dir, "missing.xlsx"), outFile: filepath.Join(dir, "out.xlsx"), summary: "2"}); err == nil {
		t.Error("expected error for missing input file")
	}

	inFile := filepath.Join(dir, "in.xlsx")
	buildWorkbook(t, inFile, map[string][][]interface{}{
		"2": sheetRows(
			[]interface{}{"1", "ProjA", "c", "abc", "2.00"},
			[]interface{}{"2", "TOTAL"},
		),
		"3": sheetRows(
			[]interface{}{"1", "ProjA", "c", "2.00", "3.00"},
			[]interface{}{"2", "TOTAL"},
		),
	})
	if err := openExcel(excelExport{inFile: inFile, outFile: filepath.Join(dir, "out.xlsx"), summary: "2", startSheet: 3, endSheet: 3}); err == nil {
		t.Error("expected error for invalid numeric cell")
	}
}

func TestSaveRowsError(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "missing", "out.xlsx")
	if err := saveRows([][]string{{"a"}}, outFile); err == nil {
		t.Fatal("expected error for missing output directory")
	}
}
