# GitHub Changelog Telegram Bot

A lightweight Go service that receives GitHub webhook events and forwards formatted changelogs/notifications directly to your Telegram chats, groups, or specific message threads (topics).

## Features

- **Push Events**: Formats and sends commit messages, authors, and branches with links to view the commits on GitHub.
- **Pull Request Events**: Formats and sends notifications when pull requests are opened, closed, or merged.
- **Secure Webhooks**: Verifies incoming payload signatures using `HMAC-SHA256` matching your configured GitHub Webhook secret.
- **Dynamic Multi-Thread & Multi-Chat Routing**: Forward notifications to different Telegram chat IDs or specific Message Thread/Topic IDs on the fly using query parameters on the webhook URL without redeploying.

## Prerequisites

- Go 1.25 or later.
- A Telegram Bot Token (created via [@BotFather](https://t.me/BotFather)).
- Your target Telegram Chat ID (group, channel, or direct chat ID).
- (Optional) Topic/Thread IDs in your Telegram Group.

## Setup Instructions

### 1. Configure Environment Variables
Copy the example environment file and fill in your variables:

```bash
cp .env.example .env
```

Edit the `.env` file with your credentials:
- `TELEGRAM_TOKEN`: Your Telegram bot token.
- `TELEGRAM_CHAT_ID`: The default Telegram chat ID to post to.
- `TELEGRAM_TOPIC_ID`: The default Telegram topic/thread ID (optional).
- `GITHUB_WEBHOOK_SECRET`: Secure webhook secret (optional).
- `PORT`: Port to listen on (defaults to `8080`).

### 2. Run the Service
You can run the service locally:

```bash
go run main.go
```

Or build the executable:

```bash
go build -o notification-bot
./notification-bot
```

## GitHub Webhook Setup

1. Go to your GitHub repository -> **Settings** -> **Webhooks** -> **Add webhook**.
2. Set the **Payload URL** using one of the routing options below.
3. Set the **Content type** to `application/json`.
4. (Optional) Provide the **Secret** matching `GITHUB_WEBHOOK_SECRET` in your `.env`.
5. Select **Let me select individual events** and choose **Pushes** and **Pull Requests**.
6. Check **Active** and click **Add webhook**.

---

## Webhook Routing Options (Query Parameters)

To support multiple chats and topics from a single deployment, you can append `chat_id` and/or `topic_id` (or `thread_id`) directly to the webhook Payload URL:

| Parameter | Type | Description |
| :--- | :--- | :--- |
| `chat_id` | `int64` | Target Telegram Chat ID. (Falls back to default `TELEGRAM_CHAT_ID`) |
| `topic_id` / `thread_id` | `int` | Target Telegram Message Thread / Topic ID. (Falls back to default `TELEGRAM_TOPIC_ID`) |

### Examples:

- **Send to default Chat & Topic** (configured in `.env`):
  ```text
  http://<your-bot-domain>/webhook
  ```

- **Send to default Chat, but a specific Topic (ID 42)**:
  ```text
  http://<your-bot-domain>/webhook?topic_id=42
  ```

- **Send to a completely different Chat & Topic**:
  ```text
  http://<your-bot-domain>/webhook?chat_id=-100987654321&topic_id=15
  ```

- **Send to the main/general thread of a group chat** (bypassing any default topic ID set in `.env`):
  ```text
  http://<your-bot-domain>/webhook?topic_id=0
  ```
