package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/joho/godotenv"
)

type PushEvent struct {
	Ref        string `json:"ref"`
	Repository struct {
		FullName string `json:"full_name"`
		HTMLURL  string `json:"html_url"`
	} `json:"repository"`
	Commits []struct {
		ID      string `json:"id"`
		Message string `json:"message"`
		Author  struct {
			Name string `json:"name"`
		} `json:"author"`
		URL string `json:"url"`
	} `json:"commits"`
	Pusher struct {
		Name string `json:"name"`
	} `json:"pusher"`
}

type PullRequestEvent struct {
	Action      string `json:"action"`
	PullRequest struct {
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		User    struct {
			Login string `json:"login"`
		} `json:"user"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
		Head struct {
			Ref string `json:"ref"`
		} `json:"head"`
		Merged bool `json:"merged"`
	} `json:"pull_request"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

var (
	tgBot           *bot.Bot
	telegramChatID  int64
	telegramTopicID int
	webhookSecret   string
)

func escapeMarkdown(text string) string {
	replacer := strings.NewReplacer(
		"_", "\\_",
		"*", "\\*",
		"[", "\\[",
		"]", "\\]",
		"(", "\\(",
		")", "\\)",
		"~", "\\~",
		"`", "\\`",
		">", "\\>",
		"#", "\\#",
		"+", "\\+",
		"-", "\\-",
		"=", "\\=",
		"|", "\\|",
		"{", "\\{",
		"}", "\\}",
		".", "\\.",
		"!", "\\!",
	)

	return replacer.Replace(text)
}

func verifySignature(secret, signature string, body []byte) bool {
	mac := hmac.New(sha256.New, []byte(secret))

	if _, err := mac.Write(body); err != nil {
		log.Printf("Failed to write HMAC body: %v", err)
		return false
	}

	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expected), []byte(signature))
}

func sendMessage(chatID int64, topicID int, text string) {
	disabled := true

	params := &bot.SendMessageParams{
		ChatID:    chatID,
		Text:      text,
		ParseMode: "MarkdownV2",
		LinkPreviewOptions: &models.LinkPreviewOptions{
			IsDisabled: &disabled,
		},
	}

	if topicID != 0 {
		params.MessageThreadID = topicID
	}

	if _, err := tgBot.SendMessage(context.Background(), params); err != nil {
		log.Printf("Failed to send Telegram message: %v", err)
	}
}

func branchLabel(branch string) string {
	switch branch {
	case "main", "master":
		return "[MAIN]"
	case "develop":
		return "[DEV]"
	default:
		return fmt.Sprintf("[%s]", strings.ToUpper(branch))
	}
}

func handleWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	defer func(Body io.ReadCloser) {
		err := Body.Close()
		if err != nil {
		}
	}(r.Body)

	if webhookSecret != "" {
		sig := r.Header.Get("X-Hub-Signature-256")

		if !verifySignature(webhookSecret, sig, body) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			log.Println("Webhook signature verification failed")
			return
		}
	}

	chatID := telegramChatID
	topicID := telegramTopicID

	if qChatID := r.URL.Query().Get("chat_id"); qChatID != "" {
		if _, err := fmt.Sscanf(qChatID, "%d", &chatID); err != nil {
			log.Printf("Invalid chat_id in query parameter: %v", err)
			http.Error(w, "Invalid chat_id", http.StatusBadRequest)
			return
		}
	}

	qTopicID := r.URL.Query().Get("topic_id")
	if qTopicID == "" {
		qTopicID = r.URL.Query().Get("thread_id")
	}
	if qTopicID != "" {
		if _, err := fmt.Sscanf(qTopicID, "%d", &topicID); err != nil {
			log.Printf("Invalid topic_id/thread_id in query parameter: %v", err)
			http.Error(w, "Invalid topic_id", http.StatusBadRequest)
			return
		}
	}

	eventType := r.Header.Get("X-GitHub-Event")

	log.Printf("Received event: %s", eventType)

	switch eventType {
	case "push":
		handlePush(chatID, topicID, body)

	case "pull_request":
		handlePullRequest(chatID, topicID, body)

	default:
		log.Printf("Ignoring unhandled event type: %s", eventType)
	}

	w.WriteHeader(http.StatusOK)
}

func handlePush(chatID int64, topicID int, body []byte) {
	var event PushEvent

	if err := json.Unmarshal(body, &event); err != nil {
		log.Printf("Failed to parse push event: %v", err)
		return
	}

	branch := strings.TrimPrefix(event.Ref, "refs/heads/")
	label := branchLabel(branch)

	if len(event.Commits) == 0 {
		log.Printf("Push event on %s had no commits, skipping", branch)
		return
	}

	for _, commit := range event.Commits {
		shortID := commit.ID

		if len(shortID) > 7 {
			shortID = shortID[:7]
		}

		escapedMsg := escapeMarkdown(commit.Message)
		quotedMsg := strings.ReplaceAll(escapedMsg, "\n", "\n> ")

		msg := fmt.Sprintf(
			"> *New Commit* %s\n"+
				"> *Repo:* `%s`\n"+
				"> *Branch:* `%s`\n"+
				"> *Commit:* `%s`\n"+
				"> *Author:* %s\n"+
				"> *Message:* %s\n"+
				">\n"+
				"> [View Commit](%s)",
			escapeMarkdown(label),
			escapeMarkdown(event.Repository.FullName),
			escapeMarkdown(branch),
			escapeMarkdown(shortID),
			escapeMarkdown(commit.Author.Name),
			quotedMsg,
			commit.URL,
		)

		sendMessage(chatID, topicID, msg)
	}
}

func handlePullRequest(chatID int64, topicID int, body []byte) {
	var event PullRequestEvent

	if err := json.Unmarshal(body, &event); err != nil {
		log.Printf("Failed to parse pull request event: %v", err)
		return
	}

	pr := event.PullRequest
	repo := event.Repository.FullName

	var header string

	switch event.Action {
	case "opened":
		header = "*Pull Request Opened*"

	case "closed":
		if pr.Merged {
			header = "*Pull Request Merged*"
		} else {
			header = "*Pull Request Closed \\(not merged\\)*"
		}

	default:
		return
	}

	escapedTitle := escapeMarkdown(pr.Title)
	quotedTitle := strings.ReplaceAll(escapedTitle, "\n", "\n> ")

	msg := fmt.Sprintf(
		"> %s\n"+
			"> *Repo:* `%s`\n"+
			"> *From:* `%s` → `%s`\n"+
			"> *Author:* %s\n"+
			"> *Title:* %s\n"+
			">\n"+
			"> [View PR](%s)",
		header,
		escapeMarkdown(repo),
		escapeMarkdown(pr.Head.Ref),
		escapeMarkdown(pr.Base.Ref),
		escapeMarkdown(pr.User.Login),
		quotedTitle,
		pr.HTMLURL,
	)

	sendMessage(chatID, topicID, msg)
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables")
	}
	token := os.Getenv("TELEGRAM_TOKEN")
	chatIDStr := os.Getenv("TELEGRAM_CHAT_ID")
	topicIDStr := os.Getenv("TELEGRAM_TOPIC_ID")

	webhookSecret = os.Getenv("GITHUB_WEBHOOK_SECRET")

	port := os.Getenv("PORT")

	if token == "" {
		log.Fatal("TELEGRAM_TOKEN is not set")
	}

	if chatIDStr == "" {
		log.Fatal("TELEGRAM_CHAT_ID is not set")
	}

	if port == "" {
		port = "8080"
	}

	if _, err := fmt.Sscanf(chatIDStr, "%d", &telegramChatID); err != nil {
		log.Fatalf("Invalid TELEGRAM_CHAT_ID: %v", err)
	}

	if topicIDStr != "" {
		if _, err := fmt.Sscanf(topicIDStr, "%d", &telegramTopicID); err != nil {
			log.Fatalf("Invalid TELEGRAM_TOPIC_ID: %v", err)
		}
	}

	var err error

	tgBot, err = bot.New(token)
	if err != nil {
		log.Fatalf("Failed to initialize Telegram bot: %v", err)
	}

	log.Printf("Bot started, listening on port %s", port)

	http.HandleFunc("/webhook", handleWebhook)

	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)

		if _, err := fmt.Fprintln(w, "ok"); err != nil {
			log.Printf("Failed to write health response: %v", err)
		}
	})

	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
