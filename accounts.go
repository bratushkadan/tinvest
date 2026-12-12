package tinvest

import (
	"context"
	"time"
)

// Account describes an investment account and the current token's access to it.
type Account struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Status      string    `json:"status"`
	AccessLevel string    `json:"accessLevel"`
	OpenedDate  time.Time `json:"openedDate"`
	ClosedDate  time.Time `json:"closedDate"`
}

// GetAccounts includes closed accounts, which can matter for historical reports.
func (c *Client) GetAccounts(ctx context.Context) ([]Account, error) {
	var response struct {
		Accounts []Account `json:"accounts"`
	}
	req := map[string]string{"status": "ACCOUNT_STATUS_ALL"}
	if err := c.post(ctx, "UsersService/GetAccounts", req, &response); err != nil {
		return nil, err
	}
	return response.Accounts, nil
}
