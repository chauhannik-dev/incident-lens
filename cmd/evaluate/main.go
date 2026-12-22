package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"
	"time"

	"incident-lens/internal/analysis"
	"incident-lens/internal/investigation"
)

func main() {
	useAI := flag.Bool("ai", false, "send synthetic fixture data to the configured Gemini model")
	flag.Parse()
	var model analysis.Analyzer
	if *useAI {
		key, name := os.Getenv("AI_API_KEY"), os.Getenv("AI_MODEL")
		if key == "" || name == "" {
			log.Fatal("-ai requires AI_API_KEY and AI_MODEL")
		}
		model = analysis.NewGemini(key, name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	report, err := investigation.EvaluateFixtures(ctx, model)
	if err != nil {
		log.Fatal(err)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		log.Fatal(err)
	}
}
