package accountsync

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
)

// Credentials stores provider-specific key/value authentication fields.
type Credentials map[string]string

// CredentialFieldOption describes a selectable option for a credential field.
type CredentialFieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// CredentialFieldSpec describes one input field required by a provider.
type CredentialFieldSpec struct {
	Key          string                  `json:"key"`
	Label        string                  `json:"label"`
	Required     bool                    `json:"required"`
	Secret       bool                    `json:"secret"`
	Placeholder  string                  `json:"placeholder,omitempty"`
	DefaultValue string                  `json:"defaultValue,omitempty"`
	Multiple     bool                    `json:"multiple,omitempty"`
	Options      []CredentialFieldOption `json:"options,omitempty"`
}

// ProviderMeta exposes non-sensitive provider metadata to the API and frontend.
type ProviderMeta struct {
	ID                 string                `json:"id"`
	DisplayName        string                `json:"displayName"`
	Description        string                `json:"description,omitempty"`
	CredentialFields   []CredentialFieldSpec `json:"credentialFields"`
	SupportedSyncModes []string              `json:"supportedSyncModes"`
	DefaultSyncMode    string                `json:"defaultSyncMode"`
	SupportsOAuth      bool                  `json:"supportsOAuth,omitempty"`
	OAuthFlow          string                `json:"oauthFlow,omitempty"`
}

// SyncedPosition represents a normalized holding snapshot returned by an external provider.
type SyncedPosition struct {
	AssetId   string
	Symbol    string
	Name      string
	Market    string
	Currency  string
	Shares    decimal.Decimal
	Price     decimal.Decimal
	CostPrice decimal.Decimal
}

// SyncedTrade represents a normalized trade fill returned by an external provider.
type SyncedTrade struct {
	ExternalID string
	AssetId    string
	Symbol     string
	Name       string
	Market     string
	Currency   string
	Type       string // "buy" or "sell"
	Source     string // Optional lot source (e.g. "dividend_reinvest"); defaults to "api_sync"
	Date       time.Time
	Shares     decimal.Decimal
	Price      decimal.Decimal
	Fee        decimal.Decimal
}

// SyncedDividend represents a normalized dividend event returned by an external provider.
type SyncedDividend struct {
	ExternalID        string
	Symbol            string
	Market            string
	PaymentDate       time.Time
	GrossAmount       decimal.Decimal
	TaxAmount         decimal.Decimal
	Currency          string
	Type              string // "cash" or "reinvest"
	ReinvestmentPrice decimal.Decimal
	ReinvestedShares  decimal.Decimal
	Note              string
}

// SyncPayload is the normalized output of a provider sync run.
type SyncPayload struct {
	Positions          []SyncedPosition
	Trades             []SyncedTrade
	Dividends          []SyncedDividend
	NextCursor         string
	UpdatedCredentials Credentials // Optional rotated OAuth tokens to persist back encrypted
	PartialSnapshot    bool        // True when any position-source or classification API failed; reconciler must not zero out missing holdings
	SyncedMarkets      []string    // Optional normalized markets covered by Positions (empty means all markets); Step 5 skips holdings outside this set
	Warnings           []string    // Non-fatal partial sync warnings surfaced to logs and status
}

// Provider is implemented by each external broker or exchange adapter.
type Provider interface {
	ID() string
	Meta() ProviderMeta
	Validate(ctx context.Context, creds Credentials) (Credentials, error)
	Sync(ctx context.Context, mode string, creds Credentials, cursor string) (*SyncPayload, error)
}

// OAuthProvider is optionally implemented by providers using OAuth 2.0
// (such as Charles Schwab) so users can authorize in a browser and exchange
// the callback URL / code for tokens.
type OAuthProvider interface {
	Provider
	BuildAuthURL(creds Credentials) (string, error)
	ExchangeCode(ctx context.Context, creds Credentials, callbackURLOrCode string) (Credentials, error)
}

// ScanOAuthProvider is optionally implemented by providers whose OAuth flow is
// driven by a server-created scan-login session (such as 同花顺爱基金) rather
// than a browser redirect callback URL.
type ScanOAuthProvider interface {
	OAuthProvider
	StartScanSession(ctx context.Context, userID uuid.UUID, creds Credentials) (authURL string, sessionID string, err error)
	ExchangeScanSession(ctx context.Context, userID uuid.UUID, creds Credentials, sessionID string) (Credentials, error)
}

// Registry holds registered account sync providers.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

func NewRegistry(providers ...Provider) *Registry {
	r := &Registry{
		providers: make(map[string]Provider, len(providers)),
	}
	for _, p := range providers {
		if p != nil {
			r.Register(p)
		}
	}
	return r
}

func (r *Registry) Register(p Provider) {
	if p == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[p.ID()] = p
}

func (r *Registry) Get(id string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[id]
	return p, ok
}

func (r *Registry) ListMeta() []ProviderMeta {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := make([]ProviderMeta, 0, len(r.providers))
	for _, p := range r.providers {
		list = append(list, p.Meta())
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].ID < list[j].ID
	})
	return list
}

// ValidateRequiredCredentials checks that all required provider credential fields are present.
func ValidateRequiredCredentials(meta ProviderMeta, creds Credentials) error {
	for _, f := range meta.CredentialFields {
		if f.Required && creds[f.Key] == "" {
			return fmt.Errorf("缺少必填凭证字段: %s", f.Label)
		}
	}
	return nil
}
