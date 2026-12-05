package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zoo-go/internal/security"
	"zoo-go/internal/store"
	"zoo-go/internal/zhipuai"
)

func main() {
	dataFile := flag.String("data", env("DATA_FILE", "data/zoo.db"), "SQLite database path")
	uploadDir := flag.String("uploads", env("UPLOAD_DIR", "data/uploads"), "local upload directory for vision moderation")
	limit := flag.Int("limit", 20, "maximum pending moments to moderate in one run")
	dryRun := flag.Bool("dry-run", false, "run AI moderation without writing verdicts to SQLite")
	delayMS := flag.Int("delay-ms", 400, "pause between Zhipu requests to stay gentle on free-tier QPS")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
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

	pending, err := st.PendingMomentsForAIReview(*limit)
	if err != nil {
		logger.Error("query pending moments", "error", err)
		os.Exit(1)
	}
	logger.Info("AI moment moderation job started", "pending", len(pending), "dryRun", *dryRun)
	if len(pending) == 0 {
		logger.Info("no pending moments awaiting AI review")
		return
	}

	aiClient := zhipuai.NewFromEnv()
	if !aiClient.Enabled() {
		if *dryRun {
			logger.Warn("ZHIPU_API_KEY not set; printing sample moderation prompt in dry-run mode")
			sample := pending[0]
			fmt.Println("--- SAMPLE MODERATION PROMPT ---")
			fmt.Println(zhipuai.BuildMomentModerationUserPrompt(zhipuai.MomentModerationInput{
				Mood: sample.Mood, PetName: sample.PetName, MilestoneText: sample.MilestoneText,
				Content: sample.Content, ImageCount: len(sample.Images),
			}))
			return
		}
		logger.Error("ZHIPU_API_KEY is required; set it in .env.local or environment")
		os.Exit(1)
	}

	approved, rejected, manual, failed := 0, 0, 0, 0
	for idx, post := range pending {
		imagePaths := resolveLocalImages(post.Images, *uploadDir)
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		verdict, err := aiClient.ModerateMoment(ctx, zhipuai.MomentModerationInput{
			Mood:          post.Mood,
			PetName:       post.PetName,
			MilestoneText: post.MilestoneText,
			Content:       post.Content,
			ImageCount:    len(post.Images),
		}, imagePaths)
		cancel()
		if err != nil {
			failed++
			logger.Warn("AI moderation call failed", "postId", post.ID, "error", err)
			continue
		}

		if *dryRun {
			logger.Info("dry-run AI verdict",
				"postId", post.ID, "model", verdict.Model, "decision", verdict.Decision,
				"risk", verdict.RiskLevel, "reason", verdict.Reason, "userNote", verdict.UserFacingNote)
		} else {
			if err := st.ApplyAIModerationResult(post.ID, verdict.Decision, verdict.RiskLevel, verdict.Reason, verdict.UserFacingNote, verdict.Model, time.Now()); err != nil {
				failed++
				logger.Warn("persist AI verdict failed", "postId", post.ID, "error", err)
				continue
			}
			logger.Info("applied AI verdict", "postId", post.ID, "model", verdict.Model, "decision", verdict.Decision, "reason", verdict.Reason)
		}

		switch verdict.Decision {
		case "APPROVE":
			approved++
		case "REJECT":
			rejected++
		default:
			manual++
		}

		if *delayMS > 0 && idx < len(pending)-1 {
			time.Sleep(time.Duration(*delayMS) * time.Millisecond)
		}
	}

	logger.Info("AI moment moderation job finished", "approved", approved, "rejected", rejected, "manual", manual, "failed", failed)
}

func resolveLocalImages(rawImages []string, uploadDir string) []string {
	out := make([]string, 0, len(rawImages))
	for _, raw := range rawImages {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
			out = append(out, s)
			continue
		}
		// Map "/uploads/foo.jpg" -> "<uploadDir>/foo.jpg"
		if strings.HasPrefix(s, "/uploads/") {
			name := filepath.Base(strings.Split(s, "?")[0])
			candidate := filepath.Join(uploadDir, name)
			if _, err := os.Stat(candidate); err == nil {
				out = append(out, candidate)
			}
			continue
		}
		// Map local miniprogram demo asset "/assets/..." -> "miniprogram/assets/..."
		if strings.HasPrefix(s, "/assets/") {
			candidate := filepath.Join("miniprogram", strings.TrimPrefix(s, "/"))
			if _, err := os.Stat(candidate); err == nil {
				out = append(out, candidate)
			}
		}
	}
	return out
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
