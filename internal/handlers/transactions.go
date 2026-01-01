package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/sammcj/up/internal/api"
	"github.com/sammcj/up/internal/models"
	"github.com/sammcj/up/templates"
)

type TransactionsHandler struct {
	auth *AuthHandler
}

func NewTransactionsHandler(auth *AuthHandler) *TransactionsHandler {
	return &TransactionsHandler{auth: auth}
}

// twoUpCookieConfig represents the config stored in the twoup_config cookie
type twoUpCookieConfig struct {
	NameMap      map[string]string      `json:"nameMap"`
	PatternRules []templates.PatternRule `json:"patternRules"`
	SelfName     string                 `json:"selfName"`
}

// getTwoUpConfig reads 2Up config from cookie (preferred) or URL params (fallback)
func (h *TransactionsHandler) getTwoUpConfig(r *http.Request) (nameMapJSON, patternRulesJSON, selfName string) {
	// Try cookie first
	if cookie, err := r.Cookie("twoup_config"); err == nil && cookie.Value != "" {
		decoded, err := url.QueryUnescape(cookie.Value)
		if err == nil {
			var config twoUpCookieConfig
			if err := json.Unmarshal([]byte(decoded), &config); err == nil {
				if len(config.NameMap) > 0 {
					if data, err := json.Marshal(config.NameMap); err == nil {
						nameMapJSON = string(data)
					}
				}
				if len(config.PatternRules) > 0 {
					if data, err := json.Marshal(config.PatternRules); err == nil {
						patternRulesJSON = string(data)
					}
				}
				selfName = config.SelfName
				log.Printf("Transactions: loaded config from cookie - %d name mappings, %d pattern rules",
					len(config.NameMap), len(config.PatternRules))
				return
			}
		}
	}

	// Fallback to URL params
	nameMapJSON = r.URL.Query().Get("name_map")
	patternRulesJSON = r.URL.Query().Get("pattern_rules")
	selfName = r.URL.Query().Get("self_name")
	return
}

// extractTxContributor extracts contributor name from a transaction (same logic as twoup.go)
func extractTxContributor(tx models.TransactionResource, patternRules []templates.PatternRule, selfName string) string {
	// Check pattern rules first
	for _, rule := range patternRules {
		var fieldValue string
		switch rule.Field {
		case "description":
			fieldValue = tx.Attributes.Description
		case "rawText":
			if tx.Attributes.RawText != nil {
				fieldValue = *tx.Attributes.RawText
			}
		case "message":
			if tx.Attributes.Message != nil {
				fieldValue = *tx.Attributes.Message
			}
		}
		if fieldValue != "" && strings.Contains(strings.ToLower(fieldValue), strings.ToLower(rule.Pattern)) {
			return rule.Contributor
		}
	}

	// Internal Up transfers have PerformingCustomer set
	if tx.Attributes.PerformingCustomer != nil {
		return tx.Attributes.PerformingCustomer.DisplayName
	}

	// Internal transfers from own accounts (Spending/Savings) belong to the API key holder
	desc := tx.Attributes.Description
	descLower := strings.ToLower(desc)
	if selfName != "" && (strings.HasPrefix(descLower, "transfer from spending") ||
		strings.HasPrefix(descLower, "transfer from savings")) {
		return selfName
	}

	// External deposits: try to parse name from description
	// Format: "Name (Bank) Reference"
	if idx := strings.Index(desc, " ("); idx > 0 {
		return desc[:idx]
	}

	// Return the description itself (allows name map to match it)
	return desc
}

// computeContributors calculates contributor for each transaction
func (h *TransactionsHandler) computeContributors(
	transactions []models.TransactionResource,
	nameMapJSON, patternRulesJSON, selfName string,
) templates.TxContributorData {
	result := templates.TxContributorData{
		Contributors: make(map[string]string),
		IsJoint:      true,
	}

	// Parse configs
	nameMap := make(map[string]string)
	if nameMapJSON != "" {
		if err := json.Unmarshal([]byte(nameMapJSON), &nameMap); err != nil {
			log.Printf("Transactions: failed to parse name_map: %v", err)
		}
	}

	var patternRules []templates.PatternRule
	if patternRulesJSON != "" {
		if err := json.Unmarshal([]byte(patternRulesJSON), &patternRules); err != nil {
			log.Printf("Transactions: failed to parse pattern_rules: %v", err)
		}
	}

	log.Printf("Transactions: computing contributors with %d name mappings, %d pattern rules, selfName=%q",
		len(nameMap), len(patternRules), selfName)

	uniqueSet := make(map[string]bool)

	for _, tx := range transactions {
		// Only compute for incoming transactions
		if tx.Attributes.Amount.ValueInBaseUnits <= 0 {
			continue
		}

		performer := extractTxContributor(tx, patternRules, selfName)
		originalDesc := tx.Attributes.Description

		// Check name map (case-insensitive lookup, also try without quotes)
		matched := false
		performerNorm := strings.Trim(performer, `"'`)
		for mapKey, mapVal := range nameMap {
			mapKeyNorm := strings.Trim(mapKey, `"'`)
			if strings.EqualFold(performerNorm, mapKeyNorm) {
				performer = mapVal
				matched = true
				break
			}
		}

		// If performer is still the raw description and no name map matched, mark as Unknown
		if !matched && performer == originalDesc {
			performer = "Unknown"
		}

		result.Contributors[tx.ID] = performer
		uniqueSet[performer] = true
	}

	// Build sorted unique names (Unknown always last, always included for filtering)
	for name := range uniqueSet {
		if name != "Unknown" {
			result.UniqueNames = append(result.UniqueNames, name)
		}
	}
	sort.Strings(result.UniqueNames)
	// Always include Unknown at the end so users can filter to find unmatched transactions
	result.UniqueNames = append(result.UniqueNames, "Unknown")

	return result
}

func (h *TransactionsHandler) parseFilters(r *http.Request) (models.TransactionFilters, templates.TransactionFilterValues) {
	q := r.URL.Query()

	since := q.Get("since")
	until := q.Get("until")

	if since != "" && !strings.Contains(since, "T") {
		since = since + "T00:00:00+11:00"
	}
	if until != "" && !strings.Contains(until, "T") {
		until = until + "T23:59:59+11:00"
	}

	apiFilters := models.TransactionFilters{
		Status:   q.Get("status"),
		Since:    since,
		Until:    until,
		Category: q.Get("category"),
		Tag:      q.Get("tag"),
		PageSize: 100,
	}

	templateFilters := templates.TransactionFilterValues{
		Status:      q.Get("status"),
		Since:       q.Get("since"),
		Until:       q.Get("until"),
		Category:    q.Get("category"),
		Search:      q.Get("search"),
		Direction:   q.Get("direction"),
		Contributor: q.Get("contributor"),
	}

	return apiFilters, templateFilters
}

func (h *TransactionsHandler) filterBySearch(transactions []models.TransactionResource, search string) []models.TransactionResource {
	if search == "" {
		return transactions
	}

	search = strings.ToLower(search)
	var filtered []models.TransactionResource

	for _, tx := range transactions {
		desc := strings.ToLower(tx.Attributes.Description)
		if strings.Contains(desc, search) {
			filtered = append(filtered, tx)
			continue
		}
		if tx.Attributes.Message != nil && strings.Contains(strings.ToLower(*tx.Attributes.Message), search) {
			filtered = append(filtered, tx)
			continue
		}
		if tx.Attributes.RawText != nil && strings.Contains(strings.ToLower(*tx.Attributes.RawText), search) {
			filtered = append(filtered, tx)
		}
	}

	return filtered
}

func (h *TransactionsHandler) filterByDirection(transactions []models.TransactionResource, direction string) []models.TransactionResource {
	if direction == "" {
		return transactions
	}

	var filtered []models.TransactionResource
	for _, tx := range transactions {
		if direction == "incoming" && tx.Attributes.Amount.ValueInBaseUnits > 0 {
			filtered = append(filtered, tx)
		} else if direction == "outgoing" && tx.Attributes.Amount.ValueInBaseUnits < 0 {
			filtered = append(filtered, tx)
		}
	}
	return filtered
}

func (h *TransactionsHandler) filterByContributor(
	transactions []models.TransactionResource,
	contributor string,
	contribData templates.TxContributorData,
) []models.TransactionResource {
	if contributor == "" {
		return transactions
	}

	var filtered []models.TransactionResource
	for _, tx := range transactions {
		if txContrib, ok := contribData.Contributors[tx.ID]; ok && txContrib == contributor {
			filtered = append(filtered, tx)
		} else if contributor == "Unknown" && (!ok || txContrib == "") {
			// Include transactions without contributor data when filtering for Unknown
			filtered = append(filtered, tx)
		}
	}
	return filtered
}

func (h *TransactionsHandler) applyFilters(transactions []models.TransactionResource, filters templates.TransactionFilterValues) []models.TransactionResource {
	result := transactions
	result = h.filterBySearch(result, filters.Search)
	result = h.filterByDirection(result, filters.Direction)
	return result
}

func (h *TransactionsHandler) buildPaginationURL(baseURL string, pageURL *string, templateFilters templates.TransactionFilterValues) string {
	if pageURL == nil {
		return ""
	}

	parsed, err := url.Parse(*pageURL)
	if err != nil {
		return ""
	}

	params := url.Values{}
	if templateFilters.Status != "" {
		params.Set("status", templateFilters.Status)
	}
	if templateFilters.Since != "" {
		params.Set("since", templateFilters.Since)
	}
	if templateFilters.Until != "" {
		params.Set("until", templateFilters.Until)
	}
	if templateFilters.Category != "" {
		params.Set("category", templateFilters.Category)
	}
	if templateFilters.Search != "" {
		params.Set("search", templateFilters.Search)
	}
	if templateFilters.Direction != "" {
		params.Set("direction", templateFilters.Direction)
	}
	if templateFilters.Contributor != "" {
		params.Set("contributor", templateFilters.Contributor)
	}

	pageAfter := parsed.Query().Get("page[after]")
	pageBefore := parsed.Query().Get("page[before]")

	if pageAfter != "" {
		params.Set("page_after", pageAfter)
	}
	if pageBefore != "" {
		params.Set("page_before", pageBefore)
	}

	if len(params) == 0 {
		return baseURL
	}
	return baseURL + "?" + params.Encode()
}

func (h *TransactionsHandler) List(w http.ResponseWriter, r *http.Request) {
	token, err := h.auth.GetToken(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	client := api.NewClient(token)
	apiFilters, templateFilters := h.parseFilters(r)

	pageAfter := r.URL.Query().Get("page_after")
	pageBefore := r.URL.Query().Get("page_before")

	var resp *models.ListTransactionsResponse
	if pageAfter != "" || pageBefore != "" {
		pageURL := "https://api.up.com.au/api/v1/transactions?"
		params := url.Values{}
		if pageAfter != "" {
			params.Set("page[after]", pageAfter)
		}
		if pageBefore != "" {
			params.Set("page[before]", pageBefore)
		}
		params.Set("page[size]", "100")

		if apiFilters.Status != "" {
			params.Set("filter[status]", apiFilters.Status)
		}
		if apiFilters.Since != "" {
			params.Set("filter[since]", apiFilters.Since)
		}
		if apiFilters.Until != "" {
			params.Set("filter[until]", apiFilters.Until)
		}
		if apiFilters.Category != "" {
			params.Set("filter[category]", apiFilters.Category)
		}

		resp, err = client.ListTransactionsByURL(pageURL + params.Encode())
	} else {
		resp, err = client.ListTransactions(apiFilters)
	}

	if err != nil {
		http.Error(w, "Failed to fetch transactions: "+err.Error(), http.StatusInternalServerError)
		return
	}

	categories, err := client.ListCategories()
	if err != nil {
		categories = &models.ListCategoriesResponse{}
	}

	// Fetch all accounts for the filter dropdown
	accounts, err := client.ListAccounts("", "")
	if err != nil {
		accounts = &models.ListAccountsResponse{}
	}

	transactions := h.applyFilters(resp.Data, templateFilters)

	prevPage := h.buildPaginationURL("/transactions", resp.Links.Prev, templateFilters)
	nextPage := h.buildPaginationURL("/transactions", resp.Links.Next, templateFilters)

	// All transactions view doesn't show contributors (not joint-specific)
	emptyContrib := templates.TxContributorData{Contributors: make(map[string]string)}

	data := templates.TransactionsPageData{
		Transactions: transactions,
		Categories:   categories.Data,
		Accounts:     accounts.Data,
		Filters:      templateFilters,
		AccountID:    "",
		AccountName:  "",
		PrevPage:     prevPage,
		NextPage:     nextPage,
		ContribData:  emptyContrib,
	}
	render(w, r, templates.Transactions(data))
}

func (h *TransactionsHandler) ListByAccount(w http.ResponseWriter, r *http.Request) {
	token, err := h.auth.GetToken(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	accountID := chi.URLParam(r, "id")
	if accountID == "" {
		http.Error(w, "Account ID required", http.StatusBadRequest)
		return
	}

	client := api.NewClient(token)

	account, err := client.GetAccount(accountID)
	if err != nil {
		http.Error(w, "Failed to fetch account: "+err.Error(), http.StatusInternalServerError)
		return
	}

	apiFilters, templateFilters := h.parseFilters(r)

	pageAfter := r.URL.Query().Get("page_after")
	pageBefore := r.URL.Query().Get("page_before")

	var resp *models.ListTransactionsResponse
	if pageAfter != "" || pageBefore != "" {
		pageURL := "https://api.up.com.au/api/v1/accounts/" + accountID + "/transactions?"
		params := url.Values{}
		if pageAfter != "" {
			params.Set("page[after]", pageAfter)
		}
		if pageBefore != "" {
			params.Set("page[before]", pageBefore)
		}
		params.Set("page[size]", "100")

		if apiFilters.Status != "" {
			params.Set("filter[status]", apiFilters.Status)
		}
		if apiFilters.Since != "" {
			params.Set("filter[since]", apiFilters.Since)
		}
		if apiFilters.Until != "" {
			params.Set("filter[until]", apiFilters.Until)
		}
		if apiFilters.Category != "" {
			params.Set("filter[category]", apiFilters.Category)
		}

		resp, err = client.ListTransactionsByURL(pageURL + params.Encode())
	} else {
		resp, err = client.ListTransactionsByAccount(accountID, apiFilters)
	}

	if err != nil {
		http.Error(w, "Failed to fetch transactions: "+err.Error(), http.StatusInternalServerError)
		return
	}

	categories, err := client.ListCategories()
	if err != nil {
		categories = &models.ListCategoriesResponse{}
	}

	// Fetch all accounts for the filter dropdown
	accounts, err := client.ListAccounts("", "")
	if err != nil {
		accounts = &models.ListAccountsResponse{}
	}

	transactions := h.applyFilters(resp.Data, templateFilters)

	// Compute contributor data for joint accounts
	var contribData templates.TxContributorData
	if account.Data.Attributes.OwnershipType == models.OwnershipJoint {
		// Parse 2Up config from cookie (preferred) or query params (fallback)
		nameMapJSON, patternRulesJSON, selfName := h.getTwoUpConfig(r)

		contribData = h.computeContributors(resp.Data, nameMapJSON, patternRulesJSON, selfName)

		// Apply contributor filter
		transactions = h.filterByContributor(transactions, templateFilters.Contributor, contribData)
	} else {
		contribData = templates.TxContributorData{Contributors: make(map[string]string)}
	}

	baseURL := "/accounts/" + accountID + "/transactions"
	prevPage := h.buildPaginationURL(baseURL, resp.Links.Prev, templateFilters)
	nextPage := h.buildPaginationURL(baseURL, resp.Links.Next, templateFilters)

	data := templates.TransactionsPageData{
		Transactions: transactions,
		Categories:   categories.Data,
		Accounts:     accounts.Data,
		Filters:      templateFilters,
		AccountID:    accountID,
		AccountName:  account.Data.Attributes.DisplayName,
		PrevPage:     prevPage,
		NextPage:     nextPage,
		ContribData:  contribData,
	}
	render(w, r, templates.Transactions(data))
}
