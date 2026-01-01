package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/sammcj/up/internal/models"
)

const baseURL = "https://api.up.com.au/api/v1"

// Client wraps the Up API
type Client struct {
	token      string
	httpClient *http.Client
}

// NewClient creates a new Up API client
func NewClient(token string) *Client {
	return &Client{
		token: token,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) doRequest(method, endpoint string, params url.Values) ([]byte, error) {
	reqURL := baseURL + endpoint
	if len(params) > 0 {
		reqURL += "?" + params.Encode()
	}

	req, err := http.NewRequest(method, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode >= 400 {
		var errResp models.ErrorResponse
		if err := json.Unmarshal(body, &errResp); err == nil && len(errResp.Errors) > 0 {
			return nil, fmt.Errorf("API error: %s - %s", errResp.Errors[0].Title, errResp.Errors[0].Detail)
		}
		return nil, fmt.Errorf("API error: status %d", resp.StatusCode)
	}

	return body, nil
}

// doRequestWithURL makes a request to an absolute URL (for pagination)
func (c *Client) doRequestWithURL(method, fullURL string) ([]byte, error) {
	req, err := http.NewRequest(method, fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode >= 400 {
		var errResp models.ErrorResponse
		if err := json.Unmarshal(body, &errResp); err == nil && len(errResp.Errors) > 0 {
			return nil, fmt.Errorf("API error: %s - %s", errResp.Errors[0].Title, errResp.Errors[0].Detail)
		}
		return nil, fmt.Errorf("API error: status %d", resp.StatusCode)
	}

	return body, nil
}

// Ping verifies the token is valid
func (c *Client) Ping() (*models.PingResponse, error) {
	body, err := c.doRequest(http.MethodGet, "/util/ping", nil)
	if err != nil {
		return nil, err
	}

	var resp models.PingResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// ListAccounts retrieves all accounts
func (c *Client) ListAccounts(accountType, ownershipType string) (*models.ListAccountsResponse, error) {
	params := url.Values{}
	params.Set("page[size]", "100")

	if accountType != "" {
		params.Set("filter[accountType]", accountType)
	}
	if ownershipType != "" {
		params.Set("filter[ownershipType]", ownershipType)
	}

	body, err := c.doRequest(http.MethodGet, "/accounts", params)
	if err != nil {
		return nil, err
	}

	var resp models.ListAccountsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// GetAccount retrieves a single account
func (c *Client) GetAccount(id string) (*models.GetAccountResponse, error) {
	body, err := c.doRequest(http.MethodGet, "/accounts/"+id, nil)
	if err != nil {
		return nil, err
	}

	var resp models.GetAccountResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// ListTransactions retrieves transactions with optional filters
func (c *Client) ListTransactions(filters models.TransactionFilters) (*models.ListTransactionsResponse, error) {
	params := url.Values{}

	pageSize := filters.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 100 {
		pageSize = 100
	}
	params.Set("page[size]", strconv.Itoa(pageSize))

	if filters.Status != "" {
		params.Set("filter[status]", filters.Status)
	}
	if filters.Since != "" {
		params.Set("filter[since]", filters.Since)
	}
	if filters.Until != "" {
		params.Set("filter[until]", filters.Until)
	}
	if filters.Category != "" {
		params.Set("filter[category]", filters.Category)
	}
	if filters.Tag != "" {
		params.Set("filter[tag]", filters.Tag)
	}

	body, err := c.doRequest(http.MethodGet, "/transactions", params)
	if err != nil {
		return nil, err
	}

	var resp models.ListTransactionsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// ListTransactionsByAccount retrieves transactions for a specific account
func (c *Client) ListTransactionsByAccount(accountID string, filters models.TransactionFilters) (*models.ListTransactionsResponse, error) {
	params := url.Values{}

	pageSize := filters.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 100 {
		pageSize = 100
	}
	params.Set("page[size]", strconv.Itoa(pageSize))

	if filters.Status != "" {
		params.Set("filter[status]", filters.Status)
	}
	if filters.Since != "" {
		params.Set("filter[since]", filters.Since)
	}
	if filters.Until != "" {
		params.Set("filter[until]", filters.Until)
	}
	if filters.Category != "" {
		params.Set("filter[category]", filters.Category)
	}
	if filters.Tag != "" {
		params.Set("filter[tag]", filters.Tag)
	}

	body, err := c.doRequest(http.MethodGet, "/accounts/"+accountID+"/transactions", params)
	if err != nil {
		return nil, err
	}

	var resp models.ListTransactionsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// ListTransactionsByURL retrieves transactions from a pagination URL
func (c *Client) ListTransactionsByURL(pageURL string) (*models.ListTransactionsResponse, error) {
	body, err := c.doRequestWithURL(http.MethodGet, pageURL)
	if err != nil {
		return nil, err
	}

	var resp models.ListTransactionsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}

// ListCategories retrieves all categories
func (c *Client) ListCategories() (*models.ListCategoriesResponse, error) {
	body, err := c.doRequest(http.MethodGet, "/categories", nil)
	if err != nil {
		return nil, err
	}

	var resp models.ListCategoriesResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	return &resp, nil
}
