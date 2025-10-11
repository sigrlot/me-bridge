package price

const (
	TokenTRON string = "TRX"
	TokenBNB  string = "BNB"
)

func DefaultTokens() []string {
	return []string{TokenTRON, TokenBNB}
}
