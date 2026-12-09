package zulip

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// Channel is the subset of Zulip's channel (stream) object the provider reads.
type Channel struct {
	ID         int64  `json:"stream_id"`
	Name       string `json:"name"`
	InviteOnly bool   `json:"invite_only"`
}

// GetChannelID looks a channel up by name.
func (c *Client) GetChannelID(ctx context.Context, name string) (int64, error) {
	var out struct {
		StreamID int64 `json:"stream_id"`
	}
	err := c.do(ctx, http.MethodGet, "/get_stream_id", url.Values{"stream": {name}}, &out)
	if err != nil {
		return 0, err
	}
	return out.StreamID, nil
}

// GetChannel returns a channel by ID.
func (c *Client) GetChannel(ctx context.Context, id int64) (*Channel, error) {
	var out struct {
		Stream Channel `json:"stream"`
	}
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/streams/%d", id), nil, &out); err != nil {
		return nil, err
	}
	return &out.Stream, nil
}

// CreateChannel creates a channel by subscribing the client's own user to it.
func (c *Client) CreateChannel(ctx context.Context, name string, inviteOnly bool) error {
	params := url.Values{
		"subscriptions": {jsonParam([]map[string]string{{"name": name}})},
		"invite_only":   {strconv.FormatBool(inviteOnly)},
	}
	return c.do(ctx, http.MethodPost, "/users/me/subscriptions", params, nil)
}

// Subscribe subscribes a user to an existing channel, by name. Zulip creates
// channels that don't exist, so check first with GetChannelID.
func (c *Client) Subscribe(ctx context.Context, channelName string, userID int64) error {
	params := url.Values{
		"subscriptions": {jsonParam([]map[string]string{{"name": channelName}})},
		"principals":    {jsonParam([]int64{userID})},
	}
	return c.do(ctx, http.MethodPost, "/users/me/subscriptions", params, nil)
}

// Unsubscribe removes a user from a channel, by name.
func (c *Client) Unsubscribe(ctx context.Context, channelName string, userID int64) error {
	params := url.Values{
		"subscriptions": {jsonParam([]string{channelName})},
		"principals":    {jsonParam([]int64{userID})},
	}
	return c.do(ctx, http.MethodDelete, "/users/me/subscriptions", params, nil)
}

// IsSubscribed reports whether a user is subscribed to a channel.
func (c *Client) IsSubscribed(ctx context.Context, userID, channelID int64) (bool, error) {
	var out struct {
		IsSubscribed bool `json:"is_subscribed"`
	}
	path := fmt.Sprintf("/users/%d/subscriptions/%d", userID, channelID)
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return false, err
	}
	return out.IsSubscribed, nil
}
