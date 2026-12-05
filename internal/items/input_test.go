package items

import (
	"strings"
	"testing"
)

func TestCreateInput(t *testing.T) {
	in := createInput{RequestID: "3088dd92-3582-4b51-91dd-a7b358958666", Title: " 猫 ", Description: " 説明 ", PriceYen: 1}
	if fields := in.normalizeAndValidate(); len(fields) != 0 || in.Title != "猫" || in.Description != "説明" {
		t.Fatal(in, fields)
	}
	badURL := "http://example.com"
	in.RequestID = strings.ToUpper(in.RequestID)
	in.Title = strings.Repeat("猫", 101)
	in.Description = " "
	in.PriceYen = 0
	in.ImageURL = &badURL
	if fields := in.normalizeAndValidate(); len(fields) != 5 {
		t.Fatal(fields)
	}
}
