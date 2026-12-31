package currency

import "time"

// freshness.go carries the apparent-freshness rule
// (LAW-BASEPROG-CURRENCY-32): an internal rewrite never makes data look
// newer than the last real source observation behind it. Carry-over and
// reassert keep the quote's own ReceivedAt; a derived quote inherits the
// oldest confirmation among its effective inputs, and an unknown-age
// input makes the derived age unknown — never "now".

// oldestConfirmation returns the oldest ReceivedAt among inputs, or 0
// (unknown) when any input's confirmation is unknown or there are no
// inputs. A derived price is only as fresh as its stalest ingredient.
func oldestConfirmation(inputs ...Quote) int64 {
	if len(inputs) == 0 {
		return 0
	}
	oldest := inputs[0].ReceivedAt
	for _, q := range inputs[1:] {
		if q.ReceivedAt < oldest {
			oldest = q.ReceivedAt
		}
	}
	if oldest <= 0 {
		return 0
	}
	return oldest
}

// derivedUpdatedAt renders an inherited confirmation instant as a
// derived quote's UpdatedAt, in the process zone every derived source
// is parsed in (see timestampLocation). Unknown confirmation renders
// empty: the money gate then fails closed on the missing timestamp
// instead of reading a fabricated "now".
func derivedUpdatedAt(seen int64) string {
	if seen <= 0 {
		return ""
	}
	return time.Unix(seen, 0).Format("2006-01-02 15:04:05")
}
