package zulip

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// Channel is the subset of Zulip's channel (stream) object the provider reads.
type Channel struct {
	ID          int64  `json:"stream_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsArchived  bool   `json:"is_archived"`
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

// CreateChannel creates a public channel with no subscribers and returns its
// ID. It fails if the name is taken, including by an archived channel.
func (c *Client) CreateChannel(ctx context.Context, name, description string) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	params := url.Values{
		"name":        {name},
		"description": {description},
		"subscribers": {"[]"},
	}
	if err := c.do(ctx, http.MethodPost, "/channels/create", params, &out); err != nil {
		return 0, err
	}
	return out.ID, nil
}

// UpdateChannel changes a channel's name or description; nil leaves one as it
// is. Zulip rejects a rename to the name the channel already has.
func (c *Client) UpdateChannel(ctx context.Context, id int64, name, description *string) error {
	params := url.Values{}
	if name != nil {
		params.Set("new_name", *name)
	}
	if description != nil {
		params.Set("description", *description)
	}
	return c.do(ctx, http.MethodPatch, fmt.Sprintf("/streams/%d", id), params, nil)
}

// ArchiveChannel archives a channel. Zulip keeps its messages and its name.
func (c *Client) ArchiveChannel(ctx context.Context, id int64) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/streams/%d", id), nil, nil)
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
