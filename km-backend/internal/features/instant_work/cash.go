package instant_work

import (
	"strings"

	"km-backend/internal/common/apperr"
)

// Cash bookings (G7): the hirer pays the worker in cash when the work ends, so nothing moves
// through the wallet and the hirer needs no balance to book. KaamMilega earns nothing on the
// booking, so the worker's pass covers fewer of them: a cash booking takes cashCreditCost credits
// (about 3 cash kaam per 10-credit pass, the client's rule) instead of 1.

const (
	PaymentWallet = "wallet"
	PaymentCash   = "cash"

	cashCreditCost = 3
)

// ErrCashNeedsCredits: the worker has fewer credits left than a cash booking takes
var ErrCashNeedsCredits = apperr.New("INSTANT_CASH_NEEDS_CREDITS", "cash kaam needs 3 pass credits. Take a wallet booking or buy a new pass")

// paymentMethod checks the method the app sent; empty means wallet
func paymentMethod(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", PaymentWallet:
		return PaymentWallet, nil
	case PaymentCash:
		return PaymentCash, nil
	}
	return "", invalid("payment_method must be wallet or cash")
}

// creditCost is how many pass credits accepting a booking paid this way takes
func creditCost(method string) int {
	if method == PaymentCash {
		return cashCreditCost
	}
	return 1
}
