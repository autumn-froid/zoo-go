package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"zoo-go/internal/domain"
	"zoo-go/internal/security"
	"zoo-go/internal/store"
	"zoo-go/internal/zhipuai"
)

func main() {
	dataFile := flag.String("data", env("DATA_FILE", "data/zoo.db"), "SQLite database path")
	dateFlag := flag.String("date", "", "target tip date YYYY-MM-DD (defaults to today local time)")
	force := flag.Bool("force", false, "regenerate tips even if already cached for today")
	dryRun := flag.Bool("dry-run", false, "preview jobs and prompts without writing to SQLite")
	delayMS := flag.Int("delay-ms", 350, "pause between Zhipu requests to stay gentle on free-tier QPS")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	now := time.Now()
	tipDate := strings.TrimSpace(*dateFlag)
	if tipDate == "" {
		tipDate = now.Format("2006-01-02")
	}

	piiCipher, err := security.NewCipher(os.Getenv("PII_ENCRYPTION_KEY"), os.Getenv("PII_HASH_KEY"))
	if err != nil {
		logger.Error("init PII cipher", "error", err)
		os.Exit(1)
	}
	st, err := store.NewWithOptions(*dataFile, store.Options{PII: piiCipher})
	if err != nil {
		logger.Error("open store", "error", err)
		os.Exit(1)
	}
	defer st.Close()

	items, err := st.ListPetsForDailyTipRefresh(tipDate, *force, now)
	if err != nil {
		logger.Error("list pets for daily tip refresh", "error", err)
		os.Exit(1)
	}
	logger.Info("daily pet tips job started", "date", tipDate, "pendingPets", len(items), "force", *force, "dryRun", *dryRun)
	if len(items) == 0 {
		logger.Info("all pets already have today's tip cached")
		return
	}

	aiClient := zhipuai.NewFromEnv()
	if !aiClient.Enabled() {
		if *dryRun {
			logger.Warn("ZHIPU_API_KEY not set; printing sample prompt in dry-run mode")
			sample := items[0]
			prompt := zhipuai.BuildDailyPetTipUserPrompt(zhipuai.DailyTipInput{
				Date: tipDate, PetName: sample.Pet.Name, Species: sample.Pet.Species,
				Breed: sample.Pet.Breed, Age: sample.Pet.Age, Flags: sample.Pet.Flags, Note: sample.Pet.Note,
				Weather: sample.Weather, TemperatureC: sample.TemperatureC, HumidityPct: sample.HumidityPct,
			})
			fmt.Println("--- SAMPLE USER PROMPT ---")
			fmt.Println(prompt)
			return
		}
		logger.Error("ZHIPU_API_KEY is required; set it in .env.local or environment")
		os.Exit(1)
	}

	okCount := 0
	failCount := 0
	for idx, item := range items {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		out, err := aiClient.GenerateDailyPetTip(ctx, zhipuai.DailyTipInput{
			Date:         tipDate,
			PetName:      item.Pet.Name,
			Species:      item.Pet.Species,
			Breed:        item.Pet.Breed,
			Age:          item.Pet.Age,
			Flags:        item.Pet.Flags,
			Note:         item.Pet.Note,
			Weather:      item.Weather,
			TemperatureC: item.TemperatureC,
			HumidityPct:  item.HumidityPct,
		})
		cancel()
		if err != nil {
			failCount++
			logger.Warn("generate tip failed", "petId", item.Pet.ID, "petName", item.Pet.Name, "error", err)
			continue
		}

		tipRecord := domain.DailyPetTip{
			Date:         tipDate,
			PetID:        item.Pet.ID,
			PetName:      item.Pet.Name,
			Species:      item.Pet.Species,
			Weather:      item.Weather,
			TemperatureC: item.TemperatureC,
			HumidityPct:  item.HumidityPct,
			Title:        out.Title,
			Tip:          out.Tip,
			Tags:         out.Tags,
		}
		if *dryRun {
			logger.Info("dry-run generated tip", "pet", item.Pet.Name, "model", out.Model, "title", out.Title, "tip", out.Tip, "tags", out.Tags)
			okCount++
		} else {
			if err := st.UpsertDailyPetTip(item.OwnerID, tipRecord, out.Model, time.Now()); err != nil {
				failCount++
				logger.Warn("save tip failed", "petId", item.Pet.ID, "error", err)
				continue
			}
			okCount++
			logger.Info("saved daily tip", "pet", item.Pet.Name, "model", out.Model, "title", out.Title)
		}

		if *delayMS > 0 && idx < len(items)-1 {
			time.Sleep(time.Duration(*delayMS) * time.Millisecond)
		}
	}

	logger.Info("daily pet tips job finished", "date", tipDate, "succeeded", okCount, "failed", failCount)
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
