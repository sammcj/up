package models

import "time"

// MoneyObject represents a monetary value in the Up API
type MoneyObject struct {
	CurrencyCode     string `json:"currencyCode"`
	Value            string `json:"value"`
	ValueInBaseUnits int64  `json:"valueInBaseUnits"`
}

// AccountTypeEnum represents the type of bank account
type AccountTypeEnum string

const (
	AccountTypeSaver         AccountTypeEnum = "SAVER"
	AccountTypeTransactional AccountTypeEnum = "TRANSACTIONAL"
	AccountTypeHomeLoan      AccountTypeEnum = "HOME_LOAN"
)

// OwnershipTypeEnum represents the ownership structure
type OwnershipTypeEnum string

const (
	OwnershipIndividual OwnershipTypeEnum = "INDIVIDUAL"
	OwnershipJoint      OwnershipTypeEnum = "JOINT"
)

// TransactionStatusEnum represents the processing status
type TransactionStatusEnum string

const (
	TransactionStatusHeld    TransactionStatusEnum = "HELD"
	TransactionStatusSettled TransactionStatusEnum = "SETTLED"
)

// PaginationLinks represents pagination links in responses
type PaginationLinks struct {
	Prev *string `json:"prev"`
	Next *string `json:"next"`
}

// PingResponse represents the response from /util/ping
type PingResponse struct {
	Meta struct {
		ID          string `json:"id"`
		StatusEmoji string `json:"statusEmoji"`
	} `json:"meta"`
}

// AccountResource represents an Up bank account
type AccountResource struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Attributes struct {
		DisplayName   string            `json:"displayName"`
		AccountType   AccountTypeEnum   `json:"accountType"`
		OwnershipType OwnershipTypeEnum `json:"ownershipType"`
		Balance       MoneyObject       `json:"balance"`
		CreatedAt     time.Time         `json:"createdAt"`
	} `json:"attributes"`
	Relationships struct {
		Transactions struct {
			Links struct {
				Related string `json:"related"`
			} `json:"links"`
		} `json:"transactions"`
	} `json:"relationships"`
	Links struct {
		Self string `json:"self"`
	} `json:"links"`
}

// ListAccountsResponse represents the response from /accounts
type ListAccountsResponse struct {
	Data  []AccountResource `json:"data"`
	Links PaginationLinks   `json:"links"`
}

// GetAccountResponse represents the response from /accounts/{id}
type GetAccountResponse struct {
	Data AccountResource `json:"data"`
}

// HoldInfoObject provides info about held transaction amounts
type HoldInfoObject struct {
	Amount        MoneyObject  `json:"amount"`
	ForeignAmount *MoneyObject `json:"foreignAmount"`
}

// RoundUpObject provides info about round-ups
type RoundUpObject struct {
	Amount       MoneyObject  `json:"amount"`
	BoostPortion *MoneyObject `json:"boostPortion"`
}

// CashbackObject provides info about cashback
type CashbackObject struct {
	Description string      `json:"description"`
	Amount      MoneyObject `json:"amount"`
}

// CardPurchaseMethodObject provides info about card transactions
type CardPurchaseMethodObject struct {
	Method           string  `json:"method"`
	CardNumberSuffix *string `json:"cardNumberSuffix"`
}

// NoteObject represents a transaction note
type NoteObject struct {
	Text string `json:"text"`
}

// CustomerObject represents the customer who initiated a transaction
type CustomerObject struct {
	DisplayName string `json:"displayName"`
}

// TransactionResource represents a transaction
type TransactionResource struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Attributes struct {
		Status             TransactionStatusEnum     `json:"status"`
		RawText            *string                   `json:"rawText"`
		Description        string                    `json:"description"`
		Message            *string                   `json:"message"`
		IsCategorizable    bool                      `json:"isCategorizable"`
		HoldInfo           *HoldInfoObject           `json:"holdInfo"`
		RoundUp            *RoundUpObject            `json:"roundUp"`
		Cashback           *CashbackObject           `json:"cashback"`
		Amount             MoneyObject               `json:"amount"`
		ForeignAmount      *MoneyObject              `json:"foreignAmount"`
		CardPurchaseMethod *CardPurchaseMethodObject `json:"cardPurchaseMethod"`
		SettledAt          *time.Time                `json:"settledAt"`
		CreatedAt          time.Time                 `json:"createdAt"`
		TransactionType    *string                   `json:"transactionType"`
		Note               *NoteObject               `json:"note"`
		PerformingCustomer *CustomerObject           `json:"performingCustomer"`
	} `json:"attributes"`
	Relationships struct {
		Account struct {
			Data struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"data"`
			Links struct {
				Related string `json:"related"`
			} `json:"links"`
		} `json:"account"`
		TransferAccount *struct {
			Data *struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"data"`
		} `json:"transferAccount"`
		Category *struct {
			Data *struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"data"`
			Links struct {
				Related string `json:"related"`
			} `json:"links"`
		} `json:"category"`
		ParentCategory *struct {
			Data *struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"data"`
		} `json:"parentCategory"`
		Tags struct {
			Data []struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"data"`
			Links struct {
				Self    string `json:"self"`
				Related string `json:"related"`
			} `json:"links"`
		} `json:"tags"`
	} `json:"relationships"`
	Links struct {
		Self string `json:"self"`
	} `json:"links"`
}

// ListTransactionsResponse represents the response from /transactions
type ListTransactionsResponse struct {
	Data  []TransactionResource `json:"data"`
	Links PaginationLinks       `json:"links"`
}

// GetTransactionResponse represents the response from /transactions/{id}
type GetTransactionResponse struct {
	Data TransactionResource `json:"data"`
}

// CategoryResource represents a category
type CategoryResource struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Attributes struct {
		Name string `json:"name"`
	} `json:"attributes"`
	Relationships struct {
		Parent struct {
			Data *struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"data"`
			Links struct {
				Related string `json:"related"`
			} `json:"links"`
		} `json:"parent"`
		Children struct {
			Data []struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"data"`
			Links struct {
				Related string `json:"related"`
			} `json:"links"`
		} `json:"children"`
	} `json:"relationships"`
	Links struct {
		Self string `json:"self"`
	} `json:"links"`
}

// ListCategoriesResponse represents the response from /categories
type ListCategoriesResponse struct {
	Data []CategoryResource `json:"data"`
}

// ErrorObject represents an API error
type ErrorObject struct {
	Status string `json:"status"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Source *struct {
		Parameter string `json:"parameter"`
		Pointer   string `json:"pointer"`
	} `json:"source"`
}

// ErrorResponse represents an error response from the API
type ErrorResponse struct {
	Errors []ErrorObject `json:"errors"`
}

// TransactionFilters contains filter parameters for transactions
type TransactionFilters struct {
	Status   string
	Since    string
	Until    string
	Category string
	Tag      string
	PageSize int
}
