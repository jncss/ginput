package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/jncss/ginput"
)

func main() {
	// ── Single-field examples ─────────────────────────────────────────────────

	// 1. Name with brackets and a default value.
	name, err := ginput.New(20).
		WithPrompt("Name:     ").
		WithBrackets().
		WithDefault("World").
		Read()
	if err != nil {
		handleErr(err)
		return
	}
	fmt.Printf("Hello, %s!\n", name)

	// 2. Digits-only code with a custom placeholder.
	code, err := ginput.New(6).
		WithPrompt("Code:     ").
		WithBrackets().
		WithPlaceholder('.').
		WithValidator(ginput.ValidDigits).
		Read()
	if err != nil {
		handleErr(err)
		return
	}
	fmt.Printf("Code: %s\n", code)

	// ── Form example ──────────────────────────────────────────────────────────

	fmt.Println()
	fmt.Println("--- Registration form (Tab / Shift-Tab / Enter to navigate, Enter on last field to submit) ---")
	fmt.Println()

	results, err := ginput.NewForm().
		Add("first", ginput.New(20).WithPrompt("First name: ").WithBrackets()).
		Add("last", ginput.New(20).WithPrompt("Last name:  ").WithBrackets()).
		Add("email", ginput.New(40).WithPrompt("Email:      ").WithBrackets()).
		Add("pass", ginput.New(32).WithPrompt("Password:   ").WithBrackets().WithMask('*')).
		AddDate("birth", ginput.NewDate("DD/MM/YYYY").WithPrompt("Birth date: ").WithBrackets().WithMax(time.Now())).
		AddSelect("lang", ginput.NewSelect().WithPrompt("Language:   ").
			WithOption("ca", "Català").WithOption("es", "Español").WithOption("en", "English")).
		AddBool("news", ginput.NewBool().WithPrompt("Newsletter: ")).
		WithRules("first", ginput.Required().Message("First name is required")).
		WithRules("email", ginput.Email()).
		WithRules("pass", ginput.Required(), ginput.MinLen(4)).
		Read()
	if err != nil {
		handleErr(err)
		return
	}
	fmt.Printf("\nWelcome, %s %s! (email: %s, born: %s, language: %s, newsletter: %s)\n",
		results["first"], results["last"], results["email"], results["birth"], results["lang"], results["news"])
}

func handleErr(err error) {
	switch {
	case errors.Is(err, ginput.ErrInterrupt):
		fmt.Println("\nCancelled.")
	case errors.Is(err, ginput.ErrEOF):
		fmt.Println("\nEOF.")
	default:
		fmt.Printf("\nError: %v\n", err)
	}
}
