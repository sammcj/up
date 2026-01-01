package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sammcj/up/internal/api"
	"github.com/sammcj/up/internal/cache"
	"github.com/sammcj/up/internal/models"
	"github.com/sammcj/up/templates"
)

// CachedTransaction is the minimal transaction data needed for 2Up calculations
type CachedTransaction struct {
	ID          string `json:"id"`
	AccountID   string `json:"accountId"`
	Amount      int64  `json:"amount"`
	Performer   string `json:"performer"`
	CreatedAt   string `json:"createdAt"`
	Description string `json:"description"`
}

type TwoUpHandler struct {
	auth  *AuthHandler
	cache *cache.TransactionCache
}

func NewTwoUpHandler(auth *AuthHandler, txCache *cache.TransactionCache) *TwoUpHandler {
	return &TwoUpHandler{auth: auth, cache: txCache}
}

func (h *TwoUpHandler) Tools(w http.ResponseWriter, r *http.Request) {
	token, err := h.auth.GetToken(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	client := api.NewClient(token)

	// Get all accounts
	allAccounts, err := client.ListAccounts("", "")
	if err != nil {
		http.Error(w, "Failed to fetch accounts: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Filter to joint accounts only
	var jointAccounts []models.AccountResource
	for _, acc := range allAccounts.Data {
		if acc.Attributes.OwnershipType == models.OwnershipJoint {
			jointAccounts = append(jointAccounts, acc)
		}
	}

	data := templates.TwoUpData{
		Accounts:         jointAccounts,
		HasJointAccounts: len(jointAccounts) > 0,
		SplitPartner1:    60,
		SplitPartner2:    40,
	}

	// Parse query params
	accountID := r.URL.Query().Get("account")
	data.Since = r.URL.Query().Get("since")
	data.Until = r.URL.Query().Get("until")
	data.BalancedSince = r.URL.Query().Get("balanced_since")
	data.NameMapJSON = r.URL.Query().Get("name_map")
	data.PatternRulesJSON = r.URL.Query().Get("pattern_rules")
	data.SelfName = r.URL.Query().Get("self_name")

	// Parse name map
	nameMap := make(map[string]string)
	if data.NameMapJSON != "" {
		_ = json.Unmarshal([]byte(data.NameMapJSON), &nameMap)
	}

	// Parse pattern rules
	var patternRules []templates.PatternRule
	if data.PatternRulesJSON != "" {
		_ = json.Unmarshal([]byte(data.PatternRulesJSON), &patternRules)
	}
	data.PatternRules = patternRules

	// Parse split ratios from query
	if p1 := r.URL.Query().Get("split1"); p1 != "" {
		if v, err := strconv.Atoi(p1); err == nil && v >= 0 && v <= 100 {
			data.SplitPartner1 = v
			data.SplitPartner2 = 100 - v
		}
	}

	// Default date range: 1 year
	if data.Since == "" {
		now := time.Now()
		data.Since = now.AddDate(-1, 0, 0).Format("2006-01-02")
	}
	if data.Until == "" {
		data.Until = time.Now().Format("2006-01-02")
	}

	// If balanced_since is set and is after the since date, use it instead
	effectiveSince := data.Since
	if data.BalancedSince != "" {
		balancedTime, err := time.Parse("2006-01-02", data.BalancedSince)
		sinceTime, err2 := time.Parse("2006-01-02", data.Since)
		if err == nil && err2 == nil && balancedTime.After(sinceTime) {
			effectiveSince = data.BalancedSince
		}
	}

	// Calculate for selected account or first available
	var selectedAccount *models.AccountResource
	if accountID != "" {
		for i := range jointAccounts {
			if jointAccounts[i].ID == accountID {
				selectedAccount = &jointAccounts[i]
				break
			}
		}
	} else if len(jointAccounts) > 0 {
		selectedAccount = &jointAccounts[0]
	}

	if selectedAccount != nil {
		data.SelectedAccount = selectedAccount

		// Fetch transactions for the account
		// Parse dates and use proper timezone
		loc := time.Local
		sinceTime, _ := time.ParseInLocation("2006-01-02", effectiveSince, loc)
		untilTime, _ := time.ParseInLocation("2006-01-02", data.Until, loc)
		// Add 23:59:59 to until date to include the full day
		untilTime = untilTime.Add(23*time.Hour + 59*time.Minute + 59*time.Second)

		sinceRFC := sinceTime.Format(time.RFC3339)
		untilRFC := untilTime.Format(time.RFC3339)

		filters := models.TransactionFilters{
			Since:    sinceRFC,
			Until:    untilRFC,
			PageSize: 100,
		}

		// Check cache first
		var allTransactions []models.TransactionResource
		if cached := h.cache.Get(selectedAccount.ID, effectiveSince, data.Until); cached != nil {
			allTransactions = cached
			log.Printf("2Up: cache hit - %d transactions (since=%s, until=%s)",
				len(allTransactions), sinceRFC, untilRFC)
		} else {
			// Fetch from API
			pageCount := 0
			resp, err := client.ListTransactionsByAccount(selectedAccount.ID, filters)
			if err == nil {
				allTransactions = append(allTransactions, resp.Data...)
				pageCount++

				// Follow pagination
				for resp.Links.Next != nil {
					resp, err = client.ListTransactionsByURL(*resp.Links.Next)
					if err != nil {
						log.Printf("2Up: pagination error on page %d: %v", pageCount+1, err)
						break
					}
					allTransactions = append(allTransactions, resp.Data...)
					pageCount++
				}
			} else {
				log.Printf("2Up: initial fetch error: %v", err)
			}
			log.Printf("2Up: fetched %d transactions across %d pages (since=%s, until=%s)",
				len(allTransactions), pageCount, sinceRFC, untilRFC)

			// Store in cache
			h.cache.Set(selectedAccount.ID, effectiveSince, data.Until, allTransactions)
		}

		// Debug: count transaction types and auto-detect selfName
		var incoming, outgoing, internalIn, externalIn, externalWithPerformer int
		for _, tx := range allTransactions {
			if tx.Attributes.Amount.ValueInBaseUnits > 0 {
				incoming++
				if tx.Relationships.TransferAccount != nil && tx.Relationships.TransferAccount.Data != nil {
					internalIn++
					// Auto-detect selfName from internal transfers (these are from the API key holder)
					if data.SelfName == "" && tx.Attributes.PerformingCustomer != nil {
						data.SelfName = tx.Attributes.PerformingCustomer.DisplayName
						log.Printf("2Up: auto-detected selfName: %s", data.SelfName)
					}
				} else {
					externalIn++
					if tx.Attributes.PerformingCustomer != nil {
						externalWithPerformer++
					}
				}
			} else {
				outgoing++
			}
		}
		log.Printf("2Up: breakdown - %d incoming (%d internal, %d external [%d with performer]), %d outgoing",
			incoming, internalIn, externalIn, externalWithPerformer, outgoing)

		// Calculate contributions
		data.Contributions, data.GrandTotal, data.Partners = h.calculateContributions(
			allTransactions,
			data.SplitPartner1,
			data.SplitPartner2,
			nameMap,
			patternRules,
			data.SelfName,
		)

		// Build minimal transaction data for client caching
		filtered := h.filterTransactions(allTransactions, selectedAccount.ID, patternRules, data.SelfName)
		log.Printf("2Up: filtered to %d contributions (excluding interest/cashback/bonuses) total: $%.2f",
			len(filtered), float64(data.GrandTotal)/100)
		for _, ct := range filtered {
			data.Transactions = append(data.Transactions, templates.CachedTx{
				ID:          ct.ID,
				AccountID:   ct.AccountID,
				Amount:      ct.Amount,
				Performer:   ct.Performer,
				CreatedAt:   ct.CreatedAt,
				Description: ct.Description,
			})
		}

		// Encode as JSON for embedding
		if txJSON, err := json.Marshal(data.Transactions); err == nil {
			data.TransactionsJSON = string(txJSON)
		}
	}

	render(w, r, templates.TwoUp(data))
}

// TransactionsAPI returns filtered transaction data as JSON for client-side caching
func (h *TwoUpHandler) TransactionsAPI(w http.ResponseWriter, r *http.Request) {
	token, err := h.auth.GetToken(r)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	accountID := r.URL.Query().Get("account")
	if accountID == "" {
		http.Error(w, "account parameter required", http.StatusBadRequest)
		return
	}

	since := r.URL.Query().Get("since")
	until := r.URL.Query().Get("until")

	if since == "" || until == "" {
		http.Error(w, "since and until parameters required", http.StatusBadRequest)
		return
	}

	// Parse pattern rules from query
	var patternRules []templates.PatternRule
	if patternRulesJSON := r.URL.Query().Get("pattern_rules"); patternRulesJSON != "" {
		_ = json.Unmarshal([]byte(patternRulesJSON), &patternRules)
	}

	selfName := r.URL.Query().Get("self_name")

	client := api.NewClient(token)

	// Fetch transactions with server-side filtering
	// Parse dates and use proper timezone
	loc := time.Local
	sinceTime, _ := time.ParseInLocation("2006-01-02", since, loc)
	untilTime, _ := time.ParseInLocation("2006-01-02", until, loc)
	untilTime = untilTime.Add(23*time.Hour + 59*time.Minute + 59*time.Second)

	sinceRFC := sinceTime.Format(time.RFC3339)
	untilRFC := untilTime.Format(time.RFC3339)

	filters := models.TransactionFilters{
		Since:    sinceRFC,
		Until:    untilRFC,
		PageSize: 100,
	}

	var result []CachedTransaction

	resp, err := client.ListTransactionsByAccount(accountID, filters)
	if err != nil {
		http.Error(w, "Failed to fetch transactions: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Process first page
	result = append(result, h.filterTransactions(resp.Data, accountID, patternRules, selfName)...)

	// Follow pagination
	for resp.Links.Next != nil {
		resp, err = client.ListTransactionsByURL(*resp.Links.Next)
		if err != nil {
			break
		}
		result = append(result, h.filterTransactions(resp.Data, accountID, patternRules, selfName)...)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

// isContribution determines if a transaction should be counted as a contribution
// Includes: internal Up transfers, PayID, external bank transfers
// Excludes: interest, cashback, cover payments
func isContribution(tx models.TransactionResource) bool {
	// Must be incoming (positive amount)
	if tx.Attributes.Amount.ValueInBaseUnits <= 0 {
		return false
	}

	desc := strings.ToLower(tx.Attributes.Description)

	// Exclude interest payments
	if strings.Contains(desc, "interest") {
		return false
	}

	// Exclude cashback/rewards
	if strings.Contains(desc, "cashback") || strings.Contains(desc, "reward") {
		return false
	}

	// Exclude Up cover payments (insurance-related)
	if strings.Contains(desc, "cover") && strings.Contains(desc, "up") {
		return false
	}

	// Exclude bonus/promotional credits
	if strings.Contains(desc, "bonus") || strings.Contains(desc, "promo") {
		return false
	}

	return true
}

// extractContributor extracts the contributor name from a transaction
// Priority: 1. Pattern rules (user-defined matching)
//
//	2. PerformingCustomer (for internal Up transfers)
//	3. Internal transfer detection (Transfer from Spending/Savings → selfName)
//	4. Description parsing (for external deposits like "Name (Bank) Reference")
//	5. "Unknown" as fallback
func extractContributor(tx models.TransactionResource, patternRules []templates.PatternRule, selfName string) string {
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
	// This will be mapped to Unknown later if no name map matches
	return desc
}

// filterTransactions filters to contributions and extracts minimal data
func (h *TwoUpHandler) filterTransactions(transactions []models.TransactionResource, accountID string, patternRules []templates.PatternRule, selfName string) []CachedTransaction {
	var result []CachedTransaction

	for _, tx := range transactions {
		if !isContribution(tx) {
			continue
		}

		performer := extractContributor(tx, patternRules, selfName)

		result = append(result, CachedTransaction{
			ID:          tx.ID,
			AccountID:   accountID,
			Amount:      tx.Attributes.Amount.ValueInBaseUnits,
			Performer:   performer,
			CreatedAt:   tx.Attributes.CreatedAt.Format(time.RFC3339),
			Description: tx.Attributes.Description,
		})
	}

	return result
}

func (h *TwoUpHandler) calculateContributions(
	transactions []models.TransactionResource,
	split1, split2 int,
	nameMap map[string]string,
	patternRules []templates.PatternRule,
	selfName string,
) ([]templates.ContributionSummary, int64, []string) {
	// Group by performer (overall totals)
	contributions := make(map[string]int64)
	counts := make(map[string]int)

	// Group by month and performer
	// monthlyTotals[month] = total for that month (all contributors)
	// monthlyContribs[performer][month] = {amount, count}
	type monthData struct {
		amount int64
		count  int
	}
	monthlyTotals := make(map[string]int64)
	monthlyContribs := make(map[string]map[string]monthData)

	for _, tx := range transactions {
		if !isContribution(tx) {
			continue
		}

		performer := extractContributor(tx, patternRules, selfName)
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

		// If performer is still the raw description (fallback case) and no name map matched, mark as Unknown
		if !matched && performer == originalDesc {
			performer = "Unknown"
		}

		amount := tx.Attributes.Amount.ValueInBaseUnits
		month := tx.Attributes.CreatedAt.Format("2006-01")

		contributions[performer] += amount
		counts[performer]++

		monthlyTotals[month] += amount

		if monthlyContribs[performer] == nil {
			monthlyContribs[performer] = make(map[string]monthData)
		}
		md := monthlyContribs[performer][month]
		md.amount += amount
		md.count++
		monthlyContribs[performer][month] = md
	}

	// Calculate overall totals
	var grandTotal int64
	var classifiedTotal int64 // Total excluding Unknown
	for name, amount := range contributions {
		grandTotal += amount
		if name != "Unknown" {
			classifiedTotal += amount
		}
	}

	// Build sorted partner list, with Unknown at the end if present
	var realPartners []string
	for name := range contributions {
		if name != "Unknown" {
			realPartners = append(realPartners, name)
		}
	}
	sort.Strings(realPartners)

	// Full list: real partners first, then Unknown if it has contributions
	partners := realPartners
	if contributions["Unknown"] > 0 {
		partners = append(partners, "Unknown")
	}

	// Get sorted list of months
	var months []string
	for m := range monthlyTotals {
		months = append(months, m)
	}
	sort.Strings(months)

	// Build summaries
	var summaries []templates.ContributionSummary
	for i, name := range partners {
		amount := contributions[name]

		var percentage float64
		if grandTotal > 0 {
			percentage = float64(amount) / float64(grandTotal) * 100
		}

		// Assign expected percentages:
		// - Unknown: 0% (unclassified transactions)
		// - First real partner: split1
		// - Second real partner: split2
		var expectedPercent float64
		if name == "Unknown" {
			expectedPercent = 0
		} else if len(realPartners) == 2 {
			if i == 0 {
				expectedPercent = float64(split1)
			} else {
				expectedPercent = float64(split2)
			}
		} else if len(realPartners) == 1 {
			expectedPercent = 100
		}

		// For real partners, calculate expected based on classified total (excluding Unknown)
		// For Unknown, expected is 0
		baseTotal := classifiedTotal
		if name == "Unknown" {
			baseTotal = grandTotal // Just for percentage display
		}
		expectedAmount := int64(float64(baseTotal) * expectedPercent / 100)
		difference := amount - expectedAmount

		// Build monthly breakdown
		var monthly []templates.MonthlyContribution
		for _, month := range months {
			// Calculate classified total for this month
			monthClassified := monthlyTotals[month]
			if contributions["Unknown"] > 0 {
				if md, ok := monthlyContribs["Unknown"][month]; ok {
					monthClassified -= md.amount
				}
			}
			monthBase := monthClassified
			if name == "Unknown" {
				monthBase = monthlyTotals[month]
			}
			expectedForMonth := int64(float64(monthBase) * expectedPercent / 100)

			md := monthlyContribs[name][month]
			monthDiff := md.amount - expectedForMonth

			// Only include months where there's a discrepancy
			if monthDiff != 0 {
				// Parse month for display
				t, _ := time.Parse("2006-01", month)
				monthly = append(monthly, templates.MonthlyContribution{
					Month:          month,
					MonthDisplay:   t.Format("Jan 2006"),
					Total:          md.amount,
					ExpectedAmount: expectedForMonth,
					Difference:     monthDiff,
					TransferCount:  md.count,
				})
			}
		}

		summaries = append(summaries, templates.ContributionSummary{
			Name:            name,
			Total:           amount,
			Percentage:      percentage,
			ExpectedPercent: expectedPercent,
			ExpectedAmount:  expectedAmount,
			Difference:      difference,
			TransferCount:   counts[name],
			Monthly:         monthly,
		})
	}

	return summaries, grandTotal, partners
}
