package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

	"bashkir-school/backend/internal/service"
)

type tgUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		MessageID int64       `json:"message_id"`
		Text      string      `json:"text"`
		Document  *attachment `json:"document"`
		Audio     *attachment `json:"audio"`
		Voice     *attachment `json:"voice"`
		From      struct {
			ID int64 `json:"id"`
		}
		Chat struct {
			ID int64 `json:"id"`
		}
	} `json:"message"`
	CallbackQuery *struct {
		ID   string `json:"id"`
		Data string `json:"data"`
		From struct {
			ID int64 `json:"id"`
		}
		Message struct {
			MessageID int64 `json:"message_id"`
			Chat      struct {
				ID int64 `json:"id"`
			}
		} `json:"message"`
	} `json:"callback_query"`
}

type Bot struct {
	app    *service.Service
	client *http.Client
}

func New(app *service.Service, client *http.Client) *Bot {
	if client == nil {
		client = &http.Client{Timeout: 55 * time.Second}
	}
	return &Bot{app: app, client: client}
}

func (b *Bot) Run(token string) {
	var offset int64
	for {
		params := url.Values{}
		params.Set("timeout", "35")
		params.Set("offset", fmt.Sprint(offset))
		res, err := b.client.Get("https://api.telegram.org/bot" + token + "/getUpdates?" + params.Encode())
		if err != nil {
			log.Println("telegram poll: transport failure")
			time.Sleep(5 * time.Second)
			continue
		}
		var response struct {
			OK     bool       `json:"ok"`
			Result []tgUpdate `json:"result"`
		}
		err = json.NewDecoder(res.Body).Decode(&response)
		res.Body.Close()
		if err != nil || !response.OK {
			log.Println("telegram response invalid:", err)
			time.Sleep(4 * time.Second)
			continue
		}
		for _, u := range response.Result {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if u.Message != nil {
				file := u.Message.Document
				if file == nil {
					file = u.Message.Audio
				}
				if file == nil {
					file = u.Message.Voice
				}
				if file != nil {
					b.receive(context.Background(), token, u.Message.From.ID, u.Message.Chat.ID, *file)
				} else {
					b.handle(context.Background(), token, u.Message.From.ID, u.Message.Chat.ID, u.Message.Text, false, u.Message.MessageID)
				}
			}
			if u.CallbackQuery != nil {
				if err := b.tgCall(token, "answerCallbackQuery", map[string]any{"callback_query_id": u.CallbackQuery.ID}); err != nil {
					log.Println("telegram callback:", err)
				}
				b.handle(context.Background(), token, u.CallbackQuery.From.ID, u.CallbackQuery.Message.Chat.ID, u.CallbackQuery.Data, true, u.CallbackQuery.Message.MessageID)
			}
		}
	}
}
