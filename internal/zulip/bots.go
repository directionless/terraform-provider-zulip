package zulip

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// Bot types, as Zulip numbers them.
const (
	BotTypeGeneric         = 1
	BotTypeIncomingWebhook = 2
)

// User is the subset of Zulip's user object the provider reads.
type User struct {
	UserID     int64  `json:"user_id"`
	Email      string `json:"email"`
	FullName   string `json:"full_name"`
	IsActive   bool   `json:"is_active"`
	IsBot      bool   `json:"is_bot"`
	BotType    *int   `json:"bot_type"`
	BotOwnerID *int64 `json:"bot_owner_id"`
}

// CreateBotRequest is what CreateBot sends.
type CreateBotRequest struct {
	FullName  string
	ShortName string
	BotType   int
}

// CreatedBot is the server's answer to CreateBot.
type CreatedBot struct {
	UserID int64  `json:"user_id"`
	APIKey string `json:"api_key"`
}

// CreateBot creates a bot owned by the client's user.
func (c *Client) CreateBot(ctx context.Context, r CreateBotRequest) (*CreatedBot, error) {
	params := url.Values{
		"full_name":  {r.FullName},
		"short_name": {r.ShortName},
		"bot_type":   {strconv.Itoa(r.BotType)},
	}
	var out CreatedBot
	if err := c.do(ctx, http.MethodPost, "/bots", params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetUser returns any user, bots and deactivated users included.
func (c *Client) GetUser(ctx context.Context, userID int64) (*User, error) {
	var out struct {
		User User `json:"user"`
	}
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/users/%d", userID), nil, &out); err != nil {
		return nil, err
	}
	return &out.User, nil
}

// GetOwnUser returns the user the client authenticates as.
func (c *Client) GetOwnUser(ctx context.Context) (*User, error) {
	var out User
	if err := c.do(ctx, http.MethodGet, "/users/me", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateBotFullName renames a bot.
func (c *Client) UpdateBotFullName(ctx context.Context, botID int64, fullName string) error {
	return c.do(ctx, http.MethodPatch, fmt.Sprintf("/bots/%d", botID),
		url.Values{"full_name": {fullName}}, nil)
}

// DeactivateBot deactivates a bot. Zulip never deletes users: the bot's
// email stays taken, and its messages stay.
func (c *Client) DeactivateBot(ctx context.Context, botID int64) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/bots/%d", botID), nil, nil)
}

// ReactivateUser reactivates a deactivated user or bot. Needs an
// organization administrator.
func (c *Client) ReactivateUser(ctx context.Context, userID int64) error {
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/users/%d/reactivate", userID), nil, nil)
}

// GetBotAPIKey returns a bot's current API key. Zulip 12.0+ lets the bot's
// owner and organization administrators read it; older servers only give
// the owner a list of their own active bots, which this falls back to.
func (c *Client) GetBotAPIKey(ctx context.Context, botID int64) (string, error) {
	var out struct {
		APIKey string `json:"api_key"`
	}
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/bots/%d/api_key", botID), nil, &out)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
		return c.getOwnedBotAPIKey(ctx, botID)
	}
	return out.APIKey, err
}

func (c *Client) getOwnedBotAPIKey(ctx context.Context, botID int64) (string, error) {
	var out struct {
		Bots []struct {
			UserID int64  `json:"user_id"`
			APIKey string `json:"api_key"`
		} `json:"bots"`
	}
	if err := c.do(ctx, http.MethodGet, "/bots", nil, &out); err != nil {
		return "", err
	}
	for _, b := range out.Bots {
		if b.UserID == botID {
			return b.APIKey, nil
		}
	}
	return "", &APIError{StatusCode: http.StatusNotFound, Code: "BAD_REQUEST",
		Msg: fmt.Sprintf("no such bot %d among the active bots this user owns", botID)}
}
