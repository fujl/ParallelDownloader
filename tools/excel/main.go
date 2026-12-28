package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const startIndex = 5

func getCell(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return row[idx]
}

func parseIntCell(row []string, idx int) (int, error) {
	value := strings.TrimSpace(getCell(row, idx))
	no, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("invalid number %q at column %d", value, idx)
	}
	return no, nil
}

func operFirstRowsLeft(firstRows [][]string, rows []string) ([][]string, error) {
	if len(firstRows) <= startIndex {
		return nil, errors.New("first sheet has no data rows")
	}

	// Fill the first empty placeholder row (excluding the trailing template row).
	for i := startIndex; i < len(firstRows)-1; i++ {
		row := firstRows[i]
		if len(row) > 1 && row[1] != "" {
			continue
		}
		no, err := parseIntCell(firstRows[i-1], 0)
		if err != nil {
			return nil, err
		}
		firstRows[i] = []string{
			strconv.Itoa(no + 1),
			getCell(rows, 1),
			getCell(rows, 2),
			getCell(rows, 3),
			getCell(rows, 4),
		}
		return firstRows, nil
	}

	// No placeholder row found: insert a new row before the trailing template row.
	insertAt := len(firstRows) - 1
	no, err := parseIntCell(firstRows[insertAt-1], 0)
	if err != nil {
		return nil, err
	}
	newRow := []string{
		strconv.Itoa(no + 1),
		getCell(rows, 1),
		getCell(rows, 2),
		getCell(rows, 3),
		getCell(rows, 4),
	}
	firstRows = append(firstRows, nil)
	copy(firstRows[insertAt+1:], firstRows[insertAt:])
	firstRows[insertAt] = newRow
	return firstRows, nil
}

func findProjectName(rows [][]string, projectName string) (int, error) {
	for i := startIndex; i < len(rows); i++ {
		if getCell(rows[i], 1) == projectName {
			return i, nil
		}
	}
	return -1, errors.New("not exist")
}

func parseFloatFromString(value string) (float64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	valueFloat, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("failed to parse float %q: %w", value, err)
	}
	return valueFloat, nil
}

func operRow(firstRows [][]string, rows [][]string) ([][]string, error) {
	for i := startIndex; i < len(rows)-1; i++ {
		row := rows[i]
		projectName := getCell(row, 1)
		if projectName == "" {
			continue
		}
		works, err := parseFloatFromString(getCell(row, 3))
		if err != nil {
			return nil, err
		}
		total, err := parseFloatFromString(getCell(row, 4))
		if err != nil {
			return nil, err
		}

		pos, err := findProjectName(firstRows, projectName)
		if err != nil {
			firstRows, err = operFirstRowsLeft(firstRows, row)
			if err != nil {
				return nil, err
			}
			continue
		}

		firstWorks, err := parseFloatFromString(getCell(firstRows[pos], 3))
		if err != nil {
			return nil, err
		}
		firstTotal, err := parseFloatFromString(getCell(firstRows[pos], 4))
		if err != nil {
			return nil, err
		}
		firstRows[pos] = []string{
			getCell(firstRows[pos], 0),
			getCell(firstRows[pos], 1),
			getCell(firstRows[pos], 2),
			fmt.Sprintf("%.2f", works+firstWorks),
			fmt.Sprintf("%.2f", total+firstTotal),
		}
	}
	return firstRows, nil
}

type excelExport struct {
	inFile     string
	outFile    string
	summary    string
	startSheet int
	endSheet   int
}

func openExcel(cfg excelExport) error {
	file, err := excelize.OpenFile(cfg.inFile)
	if err != nil {
		return fmt.Errorf("failed to open file %s: %w", cfg.inFile, err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			log.Printf("failed to close file %s: %v", cfg.inFile, err)
		}
	}()

	rows, err := file.GetRows(cfg.summary)
	if err != nil {
		return fmt.Errorf("failed to get rows from sheet %s: %w", cfg.summary, err)
	}

	for i := cfg.startSheet; i <= cfg.endSheet; i++ {
		sheet := strconv.Itoa(i)
		newRows, err := file.GetRows(sheet)
		if err != nil {
			// Sheets beyond the last one may not exist; stop at the first missing sheet.
			log.Printf("stop at sheet %s: %v", sheet, err)
			break
		}
		rows, err = operRow(rows, newRows)
		if err != nil {
			return fmt.Errorf("failed to merge sheet %s: %w", sheet, err)
		}
	}

	return saveRows(rows, cfg.outFile)
}

func convertToTitle(col int, row int) string {
	if col < 0 {
		col = 0
	}
	var letters []byte
	idx := col
	for {
		letters = append(letters, byte('A'+idx%26))
		idx = idx/26 - 1
		if idx < 0 {
			break
		}
	}
	for i, j := 0, len(letters)-1; i < j; i, j = i+1, j-1 {
		letters[i], letters[j] = letters[j], letters[i]
	}
	return string(letters) + strconv.Itoa(row+1)
}

func saveRows(rows [][]string, outFile string) error {
	f := excelize.NewFile()
	defer func() {
		if err := f.Close(); err != nil {
			log.Printf("failed to close output file: %v", err)
		}
	}()

	sheet, err := f.NewSheet("1")
	if err != nil {
		return err
	}
	for i, row := range rows {
		for j, col := range row {
			if err := f.SetCellValue("1", convertToTitle(j, i), col); err != nil {
				return err
			}
		}
	}
	f.SetActiveSheet(sheet)
	if err := f.SaveAs(outFile); err != nil {
		return err
	}
	return nil
}

func main() {
	cfg := excelExport{}
	flag.StringVar(&cfg.inFile, "in", "", "input excel file path")
	flag.StringVar(&cfg.outFile, "out", "", "output excel file path")
	flag.StringVar(&cfg.summary, "summary", "2", "summary sheet name")
	flag.IntVar(&cfg.startSheet, "start", 3, "first sheet number to merge")
	flag.IntVar(&cfg.endSheet, "end", 74, "last sheet number to merge")
	flag.Parse()

	if cfg.inFile == "" || cfg.outFile == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := openExcel(cfg); err != nil {
		log.Fatalf("excel merge failed: %v", err)
	}
	log.Printf("excel merge finished: %s", cfg.outFile)
}
